package exec

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func propagationSchema() *schema.Schema {
	scalar := &schema.Scalar{TypeName: "Int"}
	required := &schema.NonNull{OfType: scalar}
	child := &schema.Object{TypeName: "Child", Fields: map[string]*schema.Field{
		"bad": {Name: "bad", Type: required, Resolver: func(context.Context, schema.ResolveParams) (any, error) { return nil, errors.New("broken") }},
		"ok":  {Name: "ok", Type: required, Resolver: func(context.Context, schema.ResolveParams) (any, error) { return 2, nil }},
	}}
	root := &schema.Object{TypeName: "Query", Fields: map[string]*schema.Field{
		"child": {Name: "child", Type: &schema.NonNull{OfType: child}, Resolver: func(context.Context, schema.ResolveParams) (any, error) { return 1, nil }},
		"bad":   child.Fields["bad"], "ok": child.Fields["ok"],
		"values": {Name: "values", Type: &schema.List{OfType: required}, Resolver: func(context.Context, schema.ResolveParams) (any, error) { return []any{1, nil, 3}, nil }},
	}}
	sub := &schema.Object{TypeName: "Subscription", Fields: map[string]*schema.Field{
		"event": {Name: "event", Type: child, Resolver: func(context.Context, schema.ResolveParams) (any, error) {
			ch := make(chan int, 1)
			ch <- 1
			close(ch)
			return ch, nil
		}},
	}}
	return &schema.Schema{Query: root, Mutation: root, Subscription: sub, Types: map[string]schema.Type{"Query": root, "Int": scalar, "Child": child, "Subscription": sub}}
}

func propagationData(t *testing.T, data any, want string) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil || string(raw) != want {
		t.Fatalf("got %s, %v want %s", raw, err, want)
	}
}

func TestDisablePropagation(t *testing.T) {
	s := propagationSchema()
	e := New(s, nil, WithExperimentalDisableErrorPropagation(), WithDocumentCache(8), WithQueryConcurrency(2))
	strict := New(s, nil)
	const op = "query @experimental_disableErrorPropagation "
	req := core.Request{Query: op + "{ bad ok }"}
	if r := strict.Execute(t.Context(), req); len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, "Unknown directive") {
		t.Fatal(r)
	}
	for _, q := range []string{op + "@experimental_disableErrorPropagation {ok}", op + "(if:true){ok}", "{ok @experimental_disableErrorPropagation}", "{... @experimental_disableErrorPropagation {ok}}"} {
		if r := e.Execute(t.Context(), core.Request{Query: q}); len(r.Errors) == 0 || r.Data != nil {
			t.Fatalf("%s: %+v", q, r)
		}
	}
	for range 3 {
		r := e.Execute(t.Context(), req)
		propagationData(t, r.Data, `{"bad":null,"ok":2}`)
		if len(r.Errors) != 1 || r.Errors[0].Message != "broken" {
			t.Fatal(r)
		}
		if r := e.Execute(t.Context(), core.Request{Query: "{bad ok}"}); !r.DataNull {
			t.Fatal(r)
		}
	}
	for _, kind := range []string{"query", "mutation"} {
		r := e.Execute(t.Context(), core.Request{Query: kind + " @experimental_disableErrorPropagation { c:child { x:bad ok } values }"})
		propagationData(t, r.Data, `{"c":{"x":null,"ok":2},"values":[1,null,3]}`)
		if len(r.Errors) != 2 || !reflect.DeepEqual(r.Errors[0].Path, []any{"c", "x"}) || !reflect.DeepEqual(r.Errors[1].Path, []any{"values", 1}) {
			t.Fatal(r.Errors)
		}
	}
	ch, err := e.Subscribe(t.Context(), core.Request{Query: "subscription @experimental_disableErrorPropagation {event{bad ok}}"})
	if err != nil {
		t.Fatal(err)
	}
	r := <-ch
	propagationData(t, r.Data, `{"event":{"bad":null,"ok":2}}`)
	if len(r.Errors) != 1 {
		t.Fatal(r)
	}
}

func TestPartialDataIncremental(t *testing.T) {
	e := New(propagationSchema(), nil, WithExperimentalDisableErrorPropagation())
	initial, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: `query @experimental_disableErrorPropagation { values @stream(initialCount:1) ... on Query @defer {bad ok} }`})
	if len(initial.Errors) != 0 || len(patches) != 3 {
		t.Fatal(initial, patches)
	}
	for _, p := range patches {
		if p.ItemsNull {
			t.Fatal(p)
		}
		if p.Items == nil {
			propagationData(t, p.Data, `{"bad":null,"ok":2}`)
		} else if len(p.Errors) > 0 {
			propagationData(t, p.Items, `[null]`)
		}
	}
}

func TestPartialDataRequestIsolation(t *testing.T) {
	e := New(propagationSchema(), nil, WithExperimentalDisableErrorPropagation())
	ctx := e.propagationContext(t.Context(), document{Directives: []directive{{Name: disablePropagationDirective}}})
	if r := e.Execute(ctx, core.Request{Query: "{bad}"}); !r.DataNull {
		t.Fatal(r)
	}
	r := e.Execute(t.Context(), core.Request{Query: "query A @experimental_disableErrorPropagation {bad} query B {bad}", OperationName: "B"})
	if !r.DataNull {
		t.Fatal(r)
	}
	r = e.Execute(t.Context(), core.Request{Query: "{__schema{directives{name}}}"})
	raw, err := json.Marshal(r.Data)
	if err != nil || !strings.Contains(string(raw), disablePropagationDirective) {
		t.Fatalf("%s, %v, %v", raw, err, r.Errors)
	}
}
