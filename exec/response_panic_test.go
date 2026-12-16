package exec

import (
	"context"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

type panicResponseHook struct {
	plugins.Base
	calls    int
	observed []string
}

func (h *panicResponseHook) ResponseSend(context.Context, core.Response) error {
	h.calls++
	if h.calls == 1 {
		panic("observer failure")
	}
	return nil
}

func (h *panicResponseHook) Error(_ context.Context, err error) {
	h.observed = append(h.observed, err.Error())
}

func TestResponseHookPanicSubscription(t *testing.T) {
	source := make(chan *testUser, 2)
	source <- &testUser{ID: "1"}
	source <- &testUser{ID: "2"}
	close(source)
	first := &panicResponseHook{}
	last := &incrementalResponseHook{}
	s, err := schema.Build(schema.Config{Query: testQuery{}, Subscription: testSubscription{source: source}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, []plugins.Plugin{first, last}, WithClientErrorMasking("masked"))
	ctx := core.WithRequestID(t.Context(), "request-1")
	stream, err := e.Subscribe(ctx, core.Request{Query: "subscription { userCreated { id } }"})
	if err != nil {
		t.Fatal(err)
	}
	failed := <-stream
	if failed.Data != nil || len(failed.Errors) != 1 || failed.Errors[0].Message != "masked" || failed.Extensions["requestId"] != "request-1" {
		t.Fatalf("failed event: %#v", failed)
	}
	next := <-stream
	if len(next.Errors) != 0 || responseObject(t, responseObject(t, next.Data)["userCreated"])["id"] != "2" {
		t.Fatalf("second event: %#v", next)
	}
	if _, ok := <-stream; ok {
		t.Fatal("unexpected extra event")
	}
	if first.calls != 2 || last.responses != 1 {
		t.Fatalf("response calls: %d, %d", first.calls, last.responses)
	}
	if len(first.observed) != 2 || !strings.Contains(first.observed[0], "observer failure") || !strings.Contains(first.observed[1], "panic stack") || last.observed == nil {
		t.Fatalf("plugin errors: %v, %v", first.observed, last.observed)
	}
}

func TestResponseHookPanicIncremental(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: incrementalQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	hook := &panicResponseHook{}
	e := New(s, []plugins.Plugin{hook})
	initial, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: "{ friends @stream(initialCount: 0) { id } }"})
	if len(initial.Errors) != 1 || !strings.Contains(initial.Errors[0].Message, "observer failure") || initial.Data != nil || initial.HasNext != nil || len(patches) != 0 || hook.calls != 1 {
		t.Fatalf("initial: %#v, patches: %#v, calls: %d", initial, patches, hook.calls)
	}
}
