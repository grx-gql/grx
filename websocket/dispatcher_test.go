package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/grx-gql/grx/core"
)

func TestDispatcherErrorBranches(t *testing.T) {
	client, server := netPipeConn(t)
	defer client.Close()
	defer server.conn.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, client)
		close(done)
	}()

	executor := &wsCoverExecutor{stream: make(chan core.Response)}
	d := newDispatcher(server, executor, Config{MaxSubscriptions: 1})
	d.setConnCtx(context.Background())

	if _, err := d.invokeOnConnect(context.Background(), nil); err != nil {
		t.Fatalf("invoke without hook: %v", err)
	}
	d.refreshReadDeadline()
	d.startSubscription(message{Type: "subscribe"})
	d.startSubscription(message{ID: "bad-json", Type: "subscribe", Payload: json.RawMessage(`{`)})
	d.startSubscription(message{ID: "missing-query", Type: "subscribe", Payload: json.RawMessage(`{}`)})
	d.startSubscription(message{ID: "bad-kind", Type: "subscribe", Payload: json.RawMessage(`{"query":"bad"}`)})
	d.cancelSubscription("missing")
	d.cancelAll()
	_ = server.conn.Close()
	<-done
}

func TestDispatcherSubscriptionLimitsAndStreamErrors(t *testing.T) {
	client, server := netPipeConn(t)
	defer client.Close()
	defer server.conn.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, client)
		close(done)
	}()

	executor := &wsCoverExecutor{stream: make(chan core.Response), subscribeErr: errors.New("subscribe failed")}
	d := newDispatcher(server, executor, Config{MaxSubscriptions: 1})
	d.setConnCtx(context.Background())

	d.startSubscription(message{ID: "first", Type: "subscribe", Payload: json.RawMessage(`{"query":"subscription { event }"}`)})
	d.startSubscription(message{ID: "second", Type: "subscribe", Payload: json.RawMessage(`{"query":"subscription { event }"}`)})
	d.cancelSubscription("first")
	direct := &activeSubscription{id: "direct"}
	d.mu.Lock()
	d.subscriptions[direct.id] = direct
	d.mu.Unlock()
	d.runStream(context.Background(), direct, core.Request{Query: "subscription { event }"})

	_ = server.conn.Close()
	<-done
}

func TestDispatcherSendHelpersReturnWriteErrors(t *testing.T) {
	client, server := netPipeConn(t)
	_ = client.Close()
	_ = server.conn.Close()

	d := newDispatcher(server, &wsCoverExecutor{}, Config{})
	if err := d.send(message{Type: "ping"}); err == nil {
		t.Fatal("expected send write error")
	}
	if err := d.sendAck(json.RawMessage(`{"ok":true}`)); err == nil {
		t.Fatal("expected ack write error")
	}
	if err := d.sendNext(t.Context(), &activeSubscription{id: "1"}, core.Response{Data: map[string]any{"ok": true}}); err == nil {
		t.Fatal("expected next write error")
	}
	if err := d.sendError("1", errors.New("boom")); err == nil {
		t.Fatal("expected error write error")
	}
}

type cancelDuringEncoding context.CancelFunc

func (cancel cancelDuringEncoding) MarshalJSON() ([]byte, error) {
	cancel()
	return nil, errors.New("encoder failed after cancellation")
}

func TestSendNextEncodingErrors(t *testing.T) {
	client, server := netPipeConn(t)
	defer server.Close()
	client.Close()
	d := newDispatcher(server, nil, Config{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := d.sendNext(ctx, &activeSubscription{id: "canceled"}, core.Response{Data: cancelDuringEncoding(cancel)})
	if !errors.Is(err, context.Canceled) || server.isClosed() {
		t.Fatalf("canceled operation attempted a write or returned the wrong error: %v", err)
	}
	broken := &activeSubscription{id: "broken"}
	d.subscriptions[broken.id] = broken
	err = d.sendNext(t.Context(), broken, core.Response{Data: make(chan int)})
	var unsupported *json.UnsupportedTypeError
	if !errors.As(err, &unsupported) || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected both encoding and write errors, got %v", err)
	}
}
