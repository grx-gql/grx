package websocket

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"testing"
	"testing/synctest"
)

func TestDispatcherSubscribeRejections(t *testing.T) {
	for _, tc := range []struct {
		name      string
		request   string
		closeCode uint16
	}{
		{"missing ID", `{"type":"subscribe","payload":{"query":"{ ok }"}}`, wsCloseInvalidMessage},
		{"invalid payload", `{"id":"b","type":"subscribe","payload":{}}`, wsCloseInvalidMessage},
		{"duplicate ID", `{"id":"a","type":"subscribe","payload":{"query":"{ ok }"}}`, wsCloseSubscriberAlreadyExists},
		{"empty query", `{"id":"b","type":"subscribe","payload":{"query":" "}}`, 0},
		{"operation limit", `{"id":"b","type":"subscribe","payload":{"query":"{ ok }"}}`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, server := netPipeConn(t)
				defer client.Close()
				defer server.Close()
				d := newDispatcher(server, hangSubscriberExecutor{}, Config{MaxSubscriptions: 1})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				d.subscriptions["a"] = &activeSubscription{cancel: cancel}
				go d.run(t.Context())

				writeMaskedFrame(t, client, OpcodeText, []byte(`{"type":"connection_init"}`))
				if _, _, _, err := readFrame(t, client); err != nil {
					t.Fatal(err)
				}
				writeMaskedFrame(t, client, OpcodeText, []byte(tc.request))
				op, body, _, err := readFrame(t, client)
				if err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				if tc.closeCode != 0 {
					if op != OpcodeClose || len(body) < 2 || binary.BigEndian.Uint16(body) != tc.closeCode {
						t.Fatalf("expected close %d, got opcode %d body %q", tc.closeCode, op, body)
					}
					if ctx.Err() == nil {
						t.Fatal("active subscription survived the server close")
					}
					return
				}
				var msg message
				if err := json.Unmarshal(body, &msg); err != nil {
					t.Fatal(err)
				}
				if op != OpcodeText || msg.Type != "error" || msg.ID != "b" || ctx.Err() != nil {
					t.Fatalf("expected operation error with active session, got %q and context error %v", body, ctx.Err())
				}
				writeMaskedFrame(t, client, OpcodeText, []byte(`{"type":"ping"}`))
				_, pong, _, err := readFrame(t, client)
				if err != nil || string(pong) != `{"type":"pong"}` {
					t.Fatalf("expected pong, got %q, err %v", pong, err)
				}
			})
		})
	}
}
