package websocket

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grx-gql/grx/core"
)

type reproCtxKey string

func TestRequestContextValuesReachOnConnect(t *testing.T) {
	got := make(chan context.Context, 1)
	tr := New(Config{
		ConnectionInitTimeout: time.Second,
		OnConnect: func(ctx context.Context, _ json.RawMessage) (context.Context, json.RawMessage, error) {
			got <- ctx
			return ctx, json.RawMessage(`{}`), nil
		},
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parent, cancel := context.WithCancel(context.WithValue(r.Context(), reproCtxKey("session"), "sess-abc"))
		cancel()
		r = r.WithContext(parent)
		tr.Serve(w, r, &wsCoverExecutor{stream: make(chan core.Response)})
	}))
	defer server.Close()

	conn := dialHandshake(t, server.URL, Subprotocol)
	defer conn.Close()
	writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"connection_init"}`))
	if _, _, _, err := readFrame(t, conn); err != nil {
		t.Fatal(err)
	}

	select {
	case ctx := <-got:
		if v := ctx.Value(reproCtxKey("session")); v != "sess-abc" {
			t.Fatalf("OnConnect ctx missing session value, got %v", v)
		}
		if err := ctx.Err(); err != nil {
			t.Fatalf("hook inherited HTTP cancellation: %v", err)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("hook context survived disconnect")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OnConnect never fired")
	}
}

func TestShutdownCancelsPendingOnConnect(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	tr := New(Config{OnConnect: func(ctx context.Context, _ json.RawMessage) (context.Context, json.RawMessage, error) {
		close(started)
		select {
		case <-ctx.Done():
		case <-release:
		}
		return nil, nil, ctx.Err()
	}})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tr.Serve(w, r, &wsCoverExecutor{})
	}))
	defer server.Close()
	client := dialHandshake(t, server.URL, Subprotocol)
	defer client.Close()
	writeMaskedFrame(t, client, OpcodeText, []byte(`{"type":"connection_init"}`))
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("OnConnect did not start")
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- tr.Shutdown(ctx) }()
	op, body, _, err := readFrame(t, client)
	if err != nil || op != OpcodeClose || len(body) < 2 || binary.BigEndian.Uint16(body) != closeGoingAway {
		t.Fatalf("shutdown close: opcode=%d payload=%q error=%v", op, body, err)
	}
	if err := <-result; err != nil {
		t.Fatalf("shutdown waiting on OnConnect after sending 1001: %v", err)
	}
}
