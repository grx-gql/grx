package exec

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

type failingErrorObserver struct {
	plugins.Base
	calls int
}

func (o *failingErrorObserver) Error(context.Context, error) {
	o.calls++
	panic("observer failure")
}

type recordingErrorObserver struct {
	plugins.Base
	errors []error
}

func (o *recordingErrorObserver) Error(_ context.Context, err error) {
	o.errors = append(o.errors, err)
}

func TestErrorObserverPanicPreservesFieldError(t *testing.T) {
	s := roadmapAuditSchema(t)
	failure := errors.New("resolver failure")
	s.Query.Fields["broken"] = &schema.Field{Name: "broken", Type: s.Types["String"], Resolver: func(context.Context, schema.ResolveParams) (any, error) { return nil, failure }}
	first, last := &recordingErrorObserver{}, &recordingErrorObserver{}
	broken := &failingErrorObserver{}
	e := New(s, []plugins.Plugin{first, broken, last}, WithClientErrorMasking("masked"))
	res := e.Execute(t.Context(), core.Request{Query: "{ alias: broken ok }"})
	if len(res.Errors) != 1 || res.Errors[0].Message != "masked" || !reflect.DeepEqual(res.Errors[0].Path, []any{"alias"}) || len(res.Errors[0].Locations) != 1 {
		t.Fatalf("errors: %#v", res.Errors)
	}
	data := responseObject(t, res.Data)
	if v, ok := data["alias"]; !ok || v != nil || data["ok"] != "ok" {
		t.Fatalf("partial result: %#v", data)
	}
	if broken.calls != 1 || len(first.errors) != 1 || first.errors[0] != failure || len(last.errors) != 1 || last.errors[0] != failure {
		t.Fatalf("observer calls: %d, errors: %v and %v", broken.calls, first.errors, last.errors)
	}
}

func TestErrorObserverPanicSubscription(t *testing.T) {
	source := make(chan *testUser, 1)
	source <- &testUser{ID: "1"}
	close(source)
	s, err := schema.Build(schema.Config{Query: testQuery{}, Subscription: testSubscription{source: source}})
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("response failure")
	sender := &incrementalResponseHook{failure: failure}
	first, second := &failingErrorObserver{}, &failingErrorObserver{}
	last := &recordingErrorObserver{}
	e := New(s, []plugins.Plugin{sender, first, second, last}, WithClientErrorMasking("masked"))
	stream, err := e.Subscribe(t.Context(), core.Request{Query: "subscription { userCreated { id } }"})
	if err != nil {
		t.Fatal(err)
	}
	res := <-stream
	if len(res.Errors) != 1 || res.Errors[0].Message != "masked" || res.Data != nil {
		t.Fatalf("response: %#v", res)
	}
	if _, ok := <-stream; ok {
		t.Fatal("unexpected extra event")
	}
	if first.calls != 1 || second.calls != 1 || len(last.errors) != 1 || last.errors[0] != failure {
		t.Fatalf("observer calls: %d, %d, errors: %v", first.calls, second.calls, last.errors)
	}
}
