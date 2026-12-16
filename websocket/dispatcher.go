package websocket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/grx-gql/grx/core"
)

// graphql-transport-ws close codes from the protocol spec.
const (
	wsCloseInvalidMessage          uint16 = 4400
	wsCloseUnauthorized            uint16 = 4401
	wsCloseForbidden               uint16 = 4403
	wsCloseConnectionInitTimeout   uint16 = 4408
	wsCloseSubscriberAlreadyExists uint16 = 4409
	wsCloseTooManyInits            uint16 = 4429
)

type message struct {
	ID      string          `json:"id,omitempty"`
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type subscribePayload struct {
	Query         *string        `json:"query"`
	OperationName string         `json:"operationName"`
	Variables     map[string]any `json:"variables"`
	Extensions    map[string]any `json:"extensions"`
}

type ackMessage struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type errorMessage struct {
	ID      string       `json:"id,omitempty"`
	Type    string       `json:"type"`
	Payload []core.Error `json:"payload"`
}

type nextMessage struct {
	ID      string        `json:"id"`
	Type    string        `json:"type"`
	Payload core.Response `json:"payload"`
}

type activeSubscription struct {
	cancel context.CancelFunc
}

// dispatcher coordinates a single graphql-transport-ws session: it tracks
// open subscriptions by id, fans incoming messages out to the executor, and
// forwards emitted responses back to the peer.
type dispatcher struct {
	conn     *Conn
	executor core.Executor
	cfg      Config

	mu            sync.Mutex
	connInited    bool
	subscriptions map[string]*activeSubscription

	// connCtx is the context passed to executor calls. It starts as the
	// per-request context and may be replaced by OnConnect.
	connCtxMu sync.Mutex
	connCtx   context.Context
}

func newDispatcher(conn *Conn, executor core.Executor, cfg Config) *dispatcher {
	return &dispatcher{
		conn:          conn,
		executor:      executor,
		cfg:           cfg,
		subscriptions: map[string]*activeSubscription{},
	}
}

func (d *dispatcher) run(ctx context.Context) {
	d.setConnCtx(ctx)
	defer d.cancelAll()

	if timeout := d.cfg.connectionInitTimeout(); timeout > 0 {
		_ = d.conn.SetReadDeadline(time.Now().Add(timeout))
	}

	if d.cfg.PingInterval > 0 {
		stop := make(chan struct{})
		defer close(stop)
		go d.serverPings(stop)
	}

	for {
		opcode, payload, err := d.conn.ReadMessage()
		if err != nil {
			if !d.isInited() && IsTimeout(err) {
				d.conn.SendClose(wsCloseConnectionInitTimeout, "connection initialisation timeout")
			}
			return
		}
		if opcode != OpcodeText {
			continue
		}

		var msg message
		if err := json.Unmarshal(payload, &msg); err != nil {
			d.conn.SendClose(wsCloseInvalidMessage, "invalid message")
			return
		}

		if msg.Type == "connection_init" || msg.Type == "ping" || msg.Type == "pong" {
			payload := bytes.TrimSpace(msg.Payload)
			if len(payload) > 0 && payload[0] != '{' && !bytes.Equal(payload, []byte("null")) {
				d.conn.SendClose(wsCloseInvalidMessage, "message payload must be an object or null")
				return
			}
		}

		switch msg.Type {
		case "connection_init":
			if !d.markInited() {
				d.conn.SendClose(wsCloseTooManyInits, "too many initialisation requests")
				return
			}
			ackPayload, err := d.invokeOnConnect(ctx, msg.Payload)
			if err != nil {
				d.conn.SendClose(wsCloseForbidden, sanitizeReason(err.Error()))
				return
			}
			if err := d.sendAck(ackPayload); err != nil {
				return
			}
			d.refreshReadDeadline()
		case "ping":
			_ = d.send(message{Type: "pong", Payload: msg.Payload})
			d.refreshReadDeadline()
		case "pong":
			d.refreshReadDeadline()
		case "subscribe":
			if !d.isInited() {
				d.conn.SendClose(wsCloseUnauthorized, "unauthorized")
				return
			}
			d.startSubscription(msg)
			d.refreshReadDeadline()
		case "complete":
			d.cancelSubscription(msg.ID)
			d.refreshReadDeadline()
		default:
			d.conn.SendClose(wsCloseInvalidMessage, "unknown message type")
			return
		}
	}
}

// invokeOnConnect runs the configured authentication hook, if any, and
// stores the returned context for subsequent subscriptions on this socket.
func (d *dispatcher) invokeOnConnect(parent context.Context, payload json.RawMessage) (json.RawMessage, error) {
	if d.cfg.OnConnect == nil {
		return nil, nil
	}
	derived, ack, err := d.cfg.OnConnect(parent, payload)
	if err != nil {
		return nil, err
	}
	if derived != nil {
		d.setConnCtx(derived)
	}
	return ack, nil
}

func (d *dispatcher) setConnCtx(ctx context.Context) {
	d.connCtxMu.Lock()
	defer d.connCtxMu.Unlock()
	d.connCtx = ctx
}

func (d *dispatcher) currentConnCtx() context.Context {
	d.connCtxMu.Lock()
	defer d.connCtxMu.Unlock()
	return d.connCtx
}

func (d *dispatcher) refreshReadDeadline() {
	// Only initialization may replace the original connection-init deadline.
	if !d.isInited() {
		return
	}
	if d.cfg.ReadIdleTimeout <= 0 {
		_ = d.conn.SetReadDeadline(time.Time{})
		return
	}
	_ = d.conn.SetReadDeadline(time.Now().Add(d.cfg.ReadIdleTimeout))
}

func (d *dispatcher) serverPings(stop <-chan struct{}) {
	ticker := time.NewTicker(d.cfg.PingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if err := d.send(message{Type: "ping"}); err != nil {
				return
			}
		}
	}
}

func (d *dispatcher) startSubscription(msg message) {
	if msg.ID == "" {
		d.conn.SendClose(wsCloseInvalidMessage, "subscribe message must include id")
		return
	}

	var payload subscribePayload
	if err := json.Unmarshal(msg.Payload, &payload); err != nil || payload.Query == nil {
		d.conn.SendClose(wsCloseInvalidMessage, "subscribe payload must be an object containing a query string")
		return
	}
	body := core.GraphQLBody{Query: *payload.Query, OperationName: payload.OperationName, Variables: payload.Variables, Extensions: payload.Extensions}
	if strings.TrimSpace(body.Query) == "" {
		_ = d.sendError(msg.ID, errors.New("subscribe payload must include a query"))
		return
	}

	d.mu.Lock()
	if _, exists := d.subscriptions[msg.ID]; exists {
		d.mu.Unlock()
		d.conn.SendClose(wsCloseSubscriberAlreadyExists, "subscriber for id already exists")
		return
	}
	if d.cfg.MaxSubscriptions > 0 && len(d.subscriptions) >= d.cfg.MaxSubscriptions {
		d.mu.Unlock()
		_ = d.sendError(msg.ID, fmt.Errorf("active subscription limit %d exceeded", d.cfg.MaxSubscriptions))
		return
	}
	subCtx, cancel := context.WithCancel(d.currentConnCtx())
	active := &activeSubscription{cancel: cancel}
	d.subscriptions[msg.ID] = active
	d.mu.Unlock()

	go func() {
		defer d.removeSubscription(msg.ID, active)
		defer cancel()

		req := core.Request{
			Query:         body.Query,
			OperationName: body.OperationName,
			Variables:     body.Variables,
		}

		kind, err := d.executor.OperationKind(req)
		if subCtx.Err() != nil {
			return
		}
		if err != nil {
			_ = d.sendError(msg.ID, err)
			return
		}

		if kind == core.OperationSubscription {
			d.runStream(subCtx, msg.ID, body)
			return
		}

		response := d.executor.Execute(subCtx, req)
		if subCtx.Err() != nil {
			return
		}
		if err := d.sendNext(subCtx, msg.ID, response); err != nil || subCtx.Err() != nil {
			return
		}
		_ = d.send(message{ID: msg.ID, Type: "complete"})
	}()
}

func (d *dispatcher) runStream(ctx context.Context, id string, body core.GraphQLBody) {
	stream, err := d.executor.Subscribe(ctx, core.Request{
		Query:         body.Query,
		OperationName: body.OperationName,
		Variables:     body.Variables,
	})
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		_ = d.sendError(id, err)
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case res, open := <-stream:
			if ctx.Err() != nil {
				return
			}
			if !open {
				_ = d.send(message{ID: id, Type: "complete"})
				return
			}
			if err := d.sendNext(ctx, id, res); err != nil {
				return
			}
		}
	}
}

func (d *dispatcher) cancelSubscription(id string) {
	d.mu.Lock()
	active, exists := d.subscriptions[id]
	if exists {
		delete(d.subscriptions, id)
	}
	d.mu.Unlock()
	if active != nil {
		active.cancel()
	}
}

func (d *dispatcher) cancelAll() {
	d.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(d.subscriptions))
	for _, active := range d.subscriptions {
		cancels = append(cancels, active.cancel)
	}
	d.subscriptions = map[string]*activeSubscription{}
	d.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

func (d *dispatcher) removeSubscription(id string, active *activeSubscription) {
	d.mu.Lock()
	if d.subscriptions[id] == active {
		delete(d.subscriptions, id)
	}
	d.mu.Unlock()
}

func (d *dispatcher) markInited() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.connInited {
		return false
	}
	d.connInited = true
	return true
}

func (d *dispatcher) isInited() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.connInited
}

func (d *dispatcher) sendAck(payload json.RawMessage) error {
	if len(payload) == 0 {
		return d.send(message{Type: "connection_ack"})
	}
	encoded, err := json.Marshal(ackMessage{Type: "connection_ack", Payload: payload})
	if err != nil {
		return err
	}
	return d.conn.WriteText(encoded)
}

func (d *dispatcher) send(msg message) error {
	encoded, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return d.conn.WriteText(encoded)
}

func (d *dispatcher) sendNext(ctx context.Context, id string, res core.Response) error {
	encoded, err := json.Marshal(nextMessage{ID: id, Type: "next", Payload: res})
	if canceled := ctx.Err(); canceled != nil {
		return canceled
	}
	if err != nil {
		// Only encoding failures leave the socket ready for a terminal error.
		if writeErr := d.sendError(id, errors.New("failed to encode payload")); writeErr != nil {
			return errors.Join(err, writeErr)
		}
		return err
	}
	return d.conn.WriteText(encoded)
}

func (d *dispatcher) sendError(id string, err error) error {
	encoded, encodeErr := json.Marshal(errorMessage{ID: id, Type: "error", Payload: []core.Error{{Message: err.Error()}}})
	if encodeErr != nil {
		return encodeErr
	}
	return d.conn.WriteText(encoded)
}

// sanitizeReason caps the close reason to 123 bytes (RFC 6455 control frame
// payload limit minus 2 bytes for the close code) so an oversized error
// from OnConnect cannot blow the frame budget.
func sanitizeReason(reason string) string {
	const maxReason = 123
	if len(reason) <= maxReason {
		return reason
	}
	return reason[:maxReason]
}
