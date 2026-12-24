package websocket

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

func TestWriteTimeoutEndsSession(t *testing.T) {
	for _, part := range []string{"header", "payload"} {
		t.Run(part, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client, server := netPipeConn(t)
				defer client.Close()
				defer server.Close()
				server.writeTimeout = time.Second

				d := newDispatcher(server, nil, Config{ConnectionInitTimeout: -1})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				d.subscriptions["idle"] = &activeSubscription{cancel: cancel}
				go d.run(t.Context())
				synctest.Wait()

				wrote := make(chan error, 1)
				go func() { wrote <- server.WriteText([]byte("event")) }()
				if part == "payload" {
					var header [2]byte
					if _, err := io.ReadFull(client, header[:]); err != nil {
						t.Fatal(err)
					}
				}
				if err := <-wrote; !IsTimeout(err) {
					t.Fatalf("expected write timeout, got %v", err)
				}
				synctest.Wait()
				if ctx.Err() == nil {
					t.Fatal("dispatcher left another subscription running after a write timeout")
				}
			})
		})
	}
}

type failedWriteConn struct {
	net.Conn
	closeErr error
}

func (failedWriteConn) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (c failedWriteConn) Close() error            { return c.closeErr }

func TestFailedWritePreservesErrors(t *testing.T) {
	closeErr := errors.New("close failed")
	c := &Conn{conn: failedWriteConn{closeErr: closeErr}}
	if err := c.WriteText(nil); !errors.Is(err, io.ErrClosedPipe) || !errors.Is(err, closeErr) {
		t.Fatalf("expected write and close errors, got %v", err)
	}
	c = &Conn{conn: failedWriteConn{closeErr: net.ErrClosed}}
	if err := c.WriteText(nil); err != io.ErrClosedPipe {
		t.Fatalf("concurrent close obscured write error: %v", err)
	}
}
