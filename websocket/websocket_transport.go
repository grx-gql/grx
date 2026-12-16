package websocket

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/grx-gql/grx/core"
)

// Subprotocol is the only WebSocket subprotocol this transport speaks. The
// legacy Apollo subscriptions-transport-ws ("graphql-ws") protocol is
// intentionally not supported; it was deprecated in 2021 and clients that
// have not migrated should upgrade rather than be carried indefinitely.
const Subprotocol = "graphql-transport-ws"

// Default values applied when the corresponding Config field is left zero.
const (
	DefaultMaxMessageSize        = 1 << 20 // 1 MiB
	DefaultConnectionInitTimeout = 3 * time.Second
)

// Config configures a WebSocketTransport. All fields are optional; zero values
// fall back to safe production defaults documented per field.
type Config struct {
	// ConnectionInitTimeout is the maximum time the dispatcher waits for a
	// ConnectionInit message after the WebSocket handshake completes. Once
	// exceeded, the connection is closed with code 4408. Zero defaults to
	// DefaultConnectionInitTimeout (3s); a negative value disables the
	// timeout.
	ConnectionInitTimeout time.Duration

	// ReadIdleTimeout caps the time the dispatcher will wait for any next
	// frame from the peer once the connection is initialised. The deadline
	// resets after each successful ReadMessage. Zero disables the timeout.
	ReadIdleTimeout time.Duration

	// WriteTimeout caps a single frame write. Slow consumers that fail to
	// drain a frame within the deadline are closed; this is the primary
	// backpressure protection. Zero disables the timeout.
	WriteTimeout time.Duration

	// MaxMessageSize bounds the total decoded payload of a single
	// (potentially fragmented) message. Zero defaults to
	// DefaultMaxMessageSize. A negative value disables the limit.
	MaxMessageSize int64

	// CheckOrigin authorises the Origin header during the handshake.
	// Returning false fails the upgrade with HTTP 403. nil accepts every
	// origin and should not be used for browser-facing deployments.
	CheckOrigin func(r *http.Request) bool

	// OnConnect is invoked when the first ConnectionInit message arrives.
	// It receives the request-scoped context and the raw init payload
	// (typically containing auth tokens). Implementations may either:
	//
	//  - Return a derived context (used as the parent for every
	//    subscription on the connection) and an optional ack payload.
	//    A nil ack payload omits the payload from the ack message.
	//
	//  - Return an error to reject the connection. The socket is closed
	//    with code 4403 Forbidden.
	OnConnect func(ctx context.Context, payload json.RawMessage) (context.Context, json.RawMessage, error)

	// PingInterval, when non-zero, makes the server send application-level
	// ping messages on this cadence. The peer is expected to respond with
	// pong; absence of pong combined with ReadIdleTimeout causes the
	// connection to close.
	PingInterval time.Duration

	// MaxSubscriptions limits active operations on one WebSocket connection.
	// Zero disables the limit.
	MaxSubscriptions int

	// MaxConnections caps the number of concurrent WebSocket connections this
	// transport will serve. Additional upgrades are accepted and then closed
	// with code 1013 (Try Again Later). Zero disables the limit.
	MaxConnections int

	// EnablePermessageDeflate negotiates RFC 7692 permessage-deflate
	// compression when the client offers it, using no-context-takeover in both
	// directions. Zero (false) leaves messages uncompressed.
	EnablePermessageDeflate bool
}

func (c Config) maxMessageSize() int64 {
	switch {
	case c.MaxMessageSize < 0:
		return 0
	case c.MaxMessageSize == 0:
		return DefaultMaxMessageSize
	default:
		return c.MaxMessageSize
	}
}

func (c Config) connectionInitTimeout() time.Duration {
	switch {
	case c.ConnectionInitTimeout < 0:
		return 0
	case c.ConnectionInitTimeout == 0:
		return DefaultConnectionInitTimeout
	default:
		return c.ConnectionInitTimeout
	}
}

// WebSocketTransport implements core.Transport for the graphql-transport-ws
// subprotocol. Construct with New; the zero value also works and applies
// all defaults.
type WebSocketTransport struct {
	config Config

	mu       sync.Mutex
	active   map[*Conn]struct{}
	draining bool
	drained  chan struct{}
}

// New returns a WebSocketTransport ready to be registered with the server.
func New(cfg ...Config) *WebSocketTransport {
	t := &WebSocketTransport{}
	if len(cfg) > 0 {
		t.config = cfg[0]
	}
	return t
}

// register tracks an active connection for graceful shutdown and enforces the
// MaxConnections limit. It returns false when the transport is draining or the
// connection limit has been reached.
func (t *WebSocketTransport) register(c *Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.draining {
		return false
	}
	if t.config.MaxConnections > 0 && len(t.active) >= t.config.MaxConnections {
		return false
	}
	if t.active == nil {
		t.active = make(map[*Conn]struct{})
	}
	t.active[c] = struct{}{}
	return true
}

func (t *WebSocketTransport) unregister(c *Conn) {
	t.mu.Lock()
	if _, ok := t.active[c]; ok {
		delete(t.active, c)
		if t.drained != nil && len(t.active) == 0 {
			close(t.drained)
		}
	}
	t.mu.Unlock()
}

// Shutdown refuses new upgrades and sends code 1001 (Going Away) to each
// live peer. Canceling ctx interrupts pending writes and closes any remaining
// connections. Concurrent callers share the same drain.
func (t *WebSocketTransport) Shutdown(ctx context.Context) error {
	t.mu.Lock()
	start := !t.draining
	t.draining = true
	if len(t.active) == 0 {
		t.mu.Unlock()
		return nil
	}
	if start {
		t.drained = make(chan struct{})
	}
	drained := t.drained
	conns := make([]*Conn, 0, len(t.active))
	for c := range t.active {
		conns = append(conns, c)
	}
	t.mu.Unlock()

	if start && ctx.Err() == nil {
		// A stalled writer must not delay the other peers' close frames.
		frame := shutdownFrame()
		for _, c := range conns {
			go c.sendShutdown(frame)
		}
	}
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		for _, c := range conns {
			_ = c.Close()
		}
		return ctx.Err()
	}
}

// Match reports whether r is a WebSocket upgrade request.
func (*WebSocketTransport) Match(r *http.Request) bool { return IsUpgrade(r) }

// Serve performs the WebSocket handshake, verifies that the negotiated
// subprotocol is graphql-transport-ws, and runs the dispatcher loop for the
// lifetime of the session.
func (t *WebSocketTransport) Serve(w http.ResponseWriter, r *http.Request, executor core.Executor) {
	conn, err := upgrade(w, r, upgradeOptions{
		subprotocols:      []string{Subprotocol},
		checkOrigin:       t.config.CheckOrigin,
		maxMessageSize:    t.config.maxMessageSize(),
		writeTimeout:      t.config.WriteTimeout,
		permessageDeflate: t.config.EnablePermessageDeflate,
	})
	if err != nil {
		return
	}
	defer conn.Close()

	if !t.register(conn) {
		conn.SendClose(closeTryAgainLater, "connection limit reached")
		return
	}
	defer t.unregister(conn)

	// The dispatcher derives its own context for subscription resolvers so
	// they remain alive for the duration of the WebSocket session. Net-level
	// disconnect (TCP close, read timeout, etc.) makes ReadMessage fail and
	// the dispatcher's deferred cleanup cancels every in-flight subscription.
	//
	// We detach from r.Context()'s cancellation (Go's HTTP server may cancel
	// the request context immediately after the connection is hijacked,
	// which would falsely terminate every long-lived subscription) but keep
	// its Values so middleware-propagated data (session, auth, request IDs)
	// reaches OnConnect and the dispatcher.
	connCtx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()

	if conn.Subprotocol() != Subprotocol {
		conn.SendClose(closeUnsupported, "subprotocol not supported")
		return
	}
	newDispatcher(conn, executor, t.config).run(connCtx)
}
