package exec

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

type panicEndObserver struct{ plugins.Base }

func (panicEndObserver) FieldResolveEnd(context.Context, plugins.FieldContext, error) {
	panic("end observer failed")
}

type fieldEndRecorder struct {
	plugins.Base
	fields  []string
	results []error
	panics  int
}

func (o *fieldEndRecorder) FieldResolveEnd(_ context.Context, field plugins.FieldContext, err error) {
	o.fields = append(o.fields, field.FieldName)
	o.results = append(o.results, err)
}
func (o *fieldEndRecorder) Error(_ context.Context, err error) {
	if strings.Contains(err.Error(), "end observer failed") {
		o.panics++
	}
}

func TestFieldEndPanicPreservesResolverResults(t *testing.T) {
	s := roadmapAuditSchema(t)
	failure := errors.New("resolver failed")
	s.Query.Fields["broken"] = &schema.Field{Name: "broken", Type: s.Types["String"], Resolver: func(context.Context, schema.ResolveParams) (any, error) { return nil, failure }}
	observer := &fieldEndRecorder{}
	e := New(s, []plugins.Plugin{panicEndObserver{}, observer}, WithClientErrorMasking("masked"))
	res := e.Execute(t.Context(), core.Request{Query: "{ ok alias:broken }"})
	if got := roadmapAuditJSON(t, res.Data); got != `{"ok":"ok","alias":null}` || len(res.Errors) != 1 || res.Errors[0].Message != "masked" || !reflect.DeepEqual(res.Errors[0].Path, []any{"alias"}) {
		t.Fatalf("response: %#v", res)
	}
	if observer.panics != 2 || !reflect.DeepEqual(observer.fields, []string{"ok", "broken"}) || !reflect.DeepEqual(observer.results, []error{nil, failure}) {
		t.Fatalf("observer: %+v", observer)
	}
}

func TestFieldEndPanicDeferred(t *testing.T) {
	observer := &fieldEndRecorder{}
	e := New(roadmapAuditSchema(t), []plugins.Plugin{panicEndObserver{}, observer})
	initial, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: "{ ... @defer { ok } }"})
	if len(initial.Errors) != 0 || len(patches) != 1 || len(patches[0].Errors) != 0 || roadmapAuditJSON(t, patches[0].Data) != `{"ok":"ok"}` || observer.panics != 1 {
		t.Fatalf("initial: %#v, patches: %#v, observer: %+v", initial, patches, observer)
	}
}

func TestFieldEndPanicSubscription(t *testing.T) {
	source := make(chan *testUser, 2)
	source <- &testUser{ID: "1"}
	source <- &testUser{ID: "2"}
	close(source)
	s, err := schema.Build(schema.Config{Query: testQuery{}, Subscription: testSubscription{source: source}})
	if err != nil {
		t.Fatal(err)
	}
	observer := &fieldEndRecorder{}
	e := New(s, []plugins.Plugin{panicEndObserver{}, observer})
	stream, err := e.Subscribe(t.Context(), core.Request{Query: "subscription { userCreated { id } }"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"1", "2"} {
		res := <-stream
		if len(res.Errors) != 0 || responseObject(t, responseObject(t, res.Data)["userCreated"])["id"] != id {
			t.Fatalf("event: %#v", res)
		}
	}
	if _, ok := <-stream; ok {
		t.Fatal("unexpected extra event")
	}
	if observer.panics != 3 || !reflect.DeepEqual(observer.fields, []string{"userCreated", "id", "id"}) {
		t.Fatalf("observer: %+v", observer)
	}
}
