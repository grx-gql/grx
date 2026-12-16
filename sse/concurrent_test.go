package sse

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/grx-gql/grx/core"
)

func TestConcurrentMatchAndServe(t *testing.T) {
	var transport core.Transport = New(Config{MaxActiveSubscriptions: 1})
	request := sseRequest(http.MethodGet, "/graphql?query=subscription%20%7Bx%7D", nil)
	if !(Transport{}).Match(request) {
		t.Fatal("zero-value transport rejected an SSE request")
	}
	executor := newStreamingExecutor()
	close(executor.source)
	var wg sync.WaitGroup
	wg.Go(func() {
		if !transport.Match(request) {
			t.Error("concurrent match rejected an SSE request")
		}
	})
	rec := httptest.NewRecorder()
	transport.Serve(rec, request, executor)
	wg.Wait()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func BenchmarkTransportMatch(b *testing.B) {
	request := sseRequest(http.MethodGet, "/graphql", nil)
	for name, limit := range map[string]int64{"unlimited": 0, "limited": 1} {
		b.Run(name, func(b *testing.B) {
			var transport core.Transport = New(Config{MaxActiveSubscriptions: limit})
			b.ReportAllocs()
			for b.Loop() {
				if !transport.Match(request) {
					b.Fatal("expected SSE match")
				}
			}
		})
	}
}
