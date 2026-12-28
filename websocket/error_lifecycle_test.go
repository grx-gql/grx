package websocket

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/grx-gql/grx/core"
)

func TestRoadmapAuditNoCompleteAfterOperationError(t *testing.T) {
	tr := New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tr.Serve(w, r, &wsCoverExecutor{stream: make(chan core.Response)})
	}))
	defer server.Close()
	conn := dialHandshake(t, server.URL, Subprotocol)
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"connection_init"}`))
	if _, _, _, err := readFrame(t, conn); err != nil {
		t.Fatal(err)
	}
	writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"subscribe","id":"op","payload":{"query":"bad"}}`))
	_, payload, _, err := readFrame(t, conn)
	if err != nil {
		t.Fatal(err)
	}
	var msg message
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Type != "error" {
		t.Fatalf("expected operation error, got %s", payload)
	}
	writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"ping"}`))
	_, payload, _, err = readFrame(t, conn)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(payload, &msg); err != nil {
		t.Fatal(err)
	}
	if msg.Type != "pong" {
		t.Fatalf("error must terminate the operation; unexpected subsequent message: %s", payload)
	}
}

type encodingFailureExecutor struct{ wsCoverExecutor }

func (e *encodingFailureExecutor) Execute(ctx context.Context, req core.Request) core.Response {
	if req.Query == "{ ok }" {
		return e.wsCoverExecutor.Execute(ctx, req)
	}
	return core.Response{Data: make(chan int)}
}

func TestOperationEncodingFailure(t *testing.T) {
	for _, query := range []string{"{ result }", "subscription { result }"} {
		t.Run(query, func(t *testing.T) {
			stream := make(chan core.Response, 2)
			stream <- core.Response{Data: "first"}
			stream <- core.Response{Extensions: map[string]any{"trace": make(chan int)}}
			close(stream)
			executor := &encodingFailureExecutor{wsCoverExecutor{stream: stream}}
			tr := New()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				tr.Serve(w, r, executor)
			}))
			defer server.Close()
			conn := dialHandshake(t, server.URL, Subprotocol)
			defer conn.Close()
			read := func(id, kind string) string {
				t.Helper()
				op, body, _, err := readFrame(t, conn)
				if err != nil {
					t.Fatalf("reading %s: %v", kind, err)
				}
				var msg message
				if err := json.Unmarshal(body, &msg); err != nil || op != OpcodeText || msg.Type != kind || msg.ID != id {
					t.Fatalf("want %s for %q, got %s (%v)", kind, id, body, err)
				}
				return string(msg.Payload)
			}
			writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"connection_init"}`))
			read("", "connection_ack")
			writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"subscribe","id":"op","payload":{"query":"`+query+`"}}`))
			if query == "subscription { result }" {
				read("op", "next")
			}
			if payload := read("op", "error"); payload != `[{"message":"failed to encode payload"}]` {
				t.Fatalf("unexpected encoding error %s", payload)
			}
			writeMaskedFrame(t, conn, OpcodeText, []byte(`{"type":"subscribe","id":"other","payload":{"query":"{ ok }"}}`))
			read("other", "next")
			read("other", "complete")
		})
	}
}
