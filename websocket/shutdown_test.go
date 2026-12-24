package websocket

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"
)

func shutdownPeer(t *testing.T, transport *WebSocketTransport) (net.Conn, *Conn) {
	t.Helper()
	client, server := netPipeConn(t)
	if !transport.register(server) {
		t.Fatal("register failed")
	}
	go func() {
		defer transport.unregister(server)
		_, _, _ = server.ReadMessage()
	}()
	return client, server
}

func TestShutdownDeadlineInterruptsClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := New()
		client, _ := shutdownPeer(t, tr)
		defer client.Close()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- tr.Shutdown(ctx) }()
		<-ctx.Done()
		synctest.Wait()
		select {
		case err := <-result:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("shutdown: %v", err)
			}
		default:
			t.Fatal("shutdown still blocked after deadline")
		}
		if len(tr.active) != 0 {
			t.Fatal("stalled connection still registered")
		}
		if err := tr.Shutdown(t.Context()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestShutdownDrainsPeersIndependently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := New()
		first, _ := shutdownPeer(t, tr)
		defer first.Close()
		second, _ := shutdownPeer(t, tr)
		defer second.Close()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		result := make(chan error, 1)
		go func() { result <- tr.Shutdown(ctx) }()
		// Both peers should receive the close header before either drains its body.
		for _, client := range []net.Conn{first, second} {
			if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			var header [2]byte
			if _, err := io.ReadFull(client, header[:]); err != nil {
				t.Fatal(err)
			}
			if header[0] != 0x80|OpcodeClose {
				t.Fatalf("close header: %x", header)
			}
		}
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("shutdown: %v", err)
		}
		synctest.Wait()
		if len(tr.active) != 0 {
			t.Fatal("close writes survived cancellation")
		}
	})
}

func TestShutdownInterruptsPendingWrite(t *testing.T) {
	tr := New()
	client, server := shutdownPeer(t, tr)
	defer client.Close()
	wrote := make(chan error, 1)
	go func() { wrote <- server.WriteText([]byte("event")) }()
	var header [2]byte
	if _, err := io.ReadFull(client, header[:]); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	result := make(chan error, 1)
	go func() { result <- tr.Shutdown(ctx) }()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("shutdown: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown blocked behind existing frame write")
	}
	select {
	case err := <-wrote:
		if err == nil {
			t.Fatal("undrained write succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("pending write survived cancellation")
	}
}

func TestShutdownConcurrentWaiters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := New()
		client, _ := shutdownPeer(t, tr)
		defer client.Close()
		result := make(chan error, 2)
		for range 2 {
			go func() { result <- tr.Shutdown(t.Context()) }()
		}
		synctest.Wait()
		if tr.register(&Conn{}) {
			t.Fatal("accepted connection during shutdown")
		}
		if len(result) != 0 {
			t.Fatal("returned before active session drained")
		}
		op, body, fin, err := readFrame(t, client)
		if err != nil || !fin || op != OpcodeClose || len(body) < 2 || binary.BigEndian.Uint16(body) != closeGoingAway || string(body[2:]) != "server shutting down" {
			t.Fatalf("unexpected close frame opcode=%x body=%q fin=%v error=%v", op, body, fin, err)
		}
		for range 2 {
			if err := <-result; err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestShutdownHonorsShorterWriteTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := New()
		client, server := shutdownPeer(t, tr)
		defer client.Close()
		server.writeTimeout = time.Second
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		if err := tr.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
	})
}

func TestShutdownEmptyTransport(t *testing.T) {
	tr := New()
	if err := tr.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if tr.register(&Conn{}) {
		t.Fatal("accepted a connection after shutdown")
	}
}
