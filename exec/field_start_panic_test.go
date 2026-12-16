package exec

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

func TestFieldStartPanic(t *testing.T) {
	s := roadmapAuditSchema(t)
	calls := 0
	s.Query.Fields["broken"] = &schema.Field{Name: "broken", Type: s.Types["String"], Resolver: func(context.Context, schema.ResolveParams) (any, error) {
		calls++
		return "unexpected", nil
	}}
	observer := &incrementalResponseHook{}
	e := New(s, []plugins.Plugin{concurrentPanicPlugin{}, observer}, WithClientErrorMasking("masked"))
	res := e.Execute(t.Context(), core.Request{Query: "{ alias:broken ok }"})
	if got := roadmapAuditJSON(t, res.Data); got != `{"alias":null,"ok":"ok"}` {
		t.Fatalf("data: %s", got)
	}
	checkFieldStartError(t, res.Errors, []any{"alias"})
	if observer.observed == nil || !strings.Contains(observer.observed.Error(), "private hook panic") {
		t.Fatalf("observer: %v", observer.observed)
	}

	initial, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: "{ ok ... @defer { alias:broken } }"})
	if len(initial.Errors) != 0 || initial.HasNext == nil || !*initial.HasNext || len(patches) != 1 || roadmapAuditJSON(t, patches[0].Data) != `{"alias":null}` {
		t.Fatalf("initial: %#v, patches: %#v", initial, patches)
	}
	checkFieldStartError(t, patches[0].Errors, []any{"alias"})
	if calls != 0 {
		t.Fatalf("resolver ran %d times", calls)
	}
}

type startHookEvent struct {
	Name   string
	Broken *string
}
type startHookSubscription struct{}

func (startHookSubscription) Tick() <-chan startHookEvent {
	events := make(chan startHookEvent, 2)
	events <- startHookEvent{Name: "one"}
	events <- startHookEvent{Name: "two"}
	close(events)
	return events
}

func TestFieldStartPanicSubscription(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: testQuery{}, Subscription: startHookSubscription{}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, []plugins.Plugin{concurrentPanicPlugin{}}, WithClientErrorMasking("masked"))
	stream, err := e.Subscribe(t.Context(), core.Request{Query: "subscription { updates:tick { name alias:broken } }"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		res := <-stream
		checkFieldStartError(t, res.Errors, []any{"updates", "alias"})
		event := responseObject(t, responseObject(t, res.Data)["updates"])
		if v, ok := event["alias"]; !ok || v != nil || event["name"] != name {
			t.Fatalf("event: %#v", event)
		}
	}
	if _, ok := <-stream; ok {
		t.Fatal("unexpected extra event")
	}
}

func checkFieldStartError(t *testing.T, errs []core.Error, path []any) {
	t.Helper()
	if len(errs) != 1 || errs[0].Message != "masked" || !reflect.DeepEqual(errs[0].Path, path) || len(errs[0].Locations) != 1 {
		t.Fatalf("errors: %#v", errs)
	}
}
