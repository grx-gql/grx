package websocket

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/grx-gql/grx/core"
)

func TestStaleOperationCleanupPreservesReusedID(t *testing.T) {
	dispatcher := newDispatcher(nil, nil, Config{})
	_, oldCancel := context.WithCancel(context.Background())
	defer oldCancel()
	old := &activeSubscription{id: "reused", cancel: oldCancel}
	dispatcher.subscriptions["reused"] = old
	dispatcher.cancelSubscription("reused")
	replacementCtx, replacementCancel := context.WithCancel(context.Background())
	defer replacementCancel()
	dispatcher.subscriptions["reused"] = &activeSubscription{id: "reused", cancel: replacementCancel}
	// The old worker exits after the client has reused the canceled operation ID.
	dispatcher.removeSubscription(old)
	dispatcher.cancelSubscription("reused")
	if replacementCtx.Err() == nil {
		t.Fatal("old worker cleanup removed the replacement operation; client completion no longer cancels it")
	}
}

type pendingQueryExecutor struct {
	wsCoverExecutor
	started chan struct{}
	release chan struct{}
}

func (e *pendingQueryExecutor) Execute(context.Context, core.Request) core.Response {
	close(e.started)
	<-e.release
	return core.Response{Data: map[string]any{"ok": true}}
}

func TestCanceledQueryDoesNotSendResult(t *testing.T) {
	client, server := netPipeConn(t)
	defer client.Close()
	defer server.Close()
	executor := &pendingQueryExecutor{started: make(chan struct{}), release: make(chan struct{})}
	dispatcher := newDispatcher(server, executor, Config{})
	dispatcher.setConnCtx(context.Background())
	defer dispatcher.cancelAll()
	dispatcher.startSubscription(message{ID: "query", Type: "subscribe", Payload: json.RawMessage(`{"query":"{ ok }"}`)})
	select {
	case <-executor.started:
	case <-time.After(time.Second):
		t.Fatal("query did not start")
	}
	dispatcher.cancelSubscription("query")
	close(executor.release)
	if err := client.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	header := make([]byte, 2)
	count, err := client.Read(header)
	if count != 0 || !IsTimeout(err) {
		t.Fatalf("canceled query sent frame header=%v count=%d err=%v", header, count, err)
	}
}

func TestSlowClientWriteTimeoutReleasesOperation(t *testing.T) {
	client, server := netPipeConn(t)
	defer client.Close()
	defer server.Close()
	server.writeTimeout = 20 * time.Millisecond
	stream := make(chan core.Response, 1)
	stream <- core.Response{Data: map[string]any{"event": "ready"}}
	dispatcher := newDispatcher(server, &wsCoverExecutor{stream: stream}, Config{})
	dispatcher.setConnCtx(context.Background())
	defer dispatcher.cancelAll()
	dispatcher.startSubscription(message{ID: "slow", Type: "subscribe", Payload: json.RawMessage(`{"query":"subscription { event }"}`)})
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		dispatcher.mu.Lock()
		active := len(dispatcher.subscriptions)
		dispatcher.mu.Unlock()
		if active == 0 {
			return
		}
		select {
		case <-tick.C:
		case <-deadline.C:
			t.Fatal("stalled client write did not time out and release its operation")
		}
	}
}

// Hold the worker in Write after the peer has received the terminal frame.
type terminalWriteConn struct {
	net.Conn
	resume <-chan struct{}
}

func (c terminalWriteConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if err == nil && (bytes.Contains(p, []byte(`"type":"complete"`)) || bytes.Contains(p, []byte(`"type":"error"`))) {
		<-c.resume
	}
	return n, err
}

func TestTerminalFrameReleasesOperation(t *testing.T) {
	for _, tc := range []struct {
		name, query, terminal string
		subscribeErr          error
	}{
		{"query", "{ ok }", "complete", nil},
		{"stream", "subscription { event }", "complete", nil},
		{"parse error", "bad", "error", nil},
		{"encoding error", "{ result }", "error", nil},
		{"subscription error", "subscription { event }", "error", errors.New("unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, server := netPipeConn(t)
			defer client.Close()
			defer server.Close()
			resume := make(chan struct{})
			release := sync.OnceFunc(func() { close(resume) })
			defer release()
			server.conn = terminalWriteConn{server.conn, resume}
			stream := make(chan core.Response)
			close(stream)
			executor := &encodingFailureExecutor{wsCoverExecutor{stream: stream, subscribeErr: tc.subscribeErr}}
			d := newDispatcher(server, executor, Config{MaxSubscriptions: 1})
			d.setConnCtx(t.Context())
			defer d.cancelAll()
			read := func(kind string) {
				t.Helper()
				_, data, _, err := readFrame(t, client)
				var msg message
				if err != nil || json.Unmarshal(data, &msg) != nil || msg.Type != kind || msg.ID != "id" {
					t.Fatalf("expected %s, got %s (%v)", kind, data, err)
				}
			}
			d.startSubscription(message{ID: "id", Payload: json.RawMessage(`{"query":"` + tc.query + `"}`)})
			if tc.name == "query" {
				read("next")
			}
			read(tc.terminal)
			d.mu.Lock()
			remaining := len(d.subscriptions)
			d.mu.Unlock()
			if remaining != 0 {
				t.Fatalf("operation still registered after %s", tc.terminal)
			}
			d.startSubscription(message{ID: "id", Payload: json.RawMessage(`{"query":"{ ok }"}`)})
			release()
			read("next")
			read("complete")
		})
	}
}

func TestStaleTerminalCannotFinishReplacement(t *testing.T) {
	client, server := netPipeConn(t)
	defer server.Close()
	client.Close()
	d := newDispatcher(server, nil, Config{})
	current := &activeSubscription{id: "id"}
	d.subscriptions[current.id] = current
	err := d.finish(t.Context(), &activeSubscription{id: "id"}, nil)
	if !errors.Is(err, context.Canceled) || server.isClosed() || d.subscriptions[current.id] != current {
		t.Fatalf("stale completion affected the socket or its replacement: %v", err)
	}
}
