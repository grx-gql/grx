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

type fieldFailures struct {
	plugins.FieldErrorsOnly
	paths [][]string
	errs  []error
}

func (p *fieldFailures) FieldResolveError(_ context.Context, path []string, err error) {
	p.paths = append(p.paths, path)
	p.errs = append(p.errs, err)
}

func TestFieldErrorsOnly(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: orderedListQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	failures := &fieldFailures{}
	e := New(s, []plugins.Plugin{failures}, WithClientErrorMasking("hidden"))
	req := core.Request{Query: `{ rows:items { label:name id } }`}
	if resp := e.Execute(t.Context(), req); len(resp.Errors) != 0 || len(failures.errs) != 0 {
		t.Fatalf("response errors=%v hook errors=%v", resp.Errors, failures.errs)
	}
	raw := errors.New("private")
	s.Types["orderedListRow"].(*schema.Object).Fields["name"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
		return nil, raw
	}
	resp := e.Execute(t.Context(), req)
	want := [][]string{{"rows", "0", "label"}, {"rows", "1", "label"}}
	if !reflect.DeepEqual(failures.paths, want) || len(failures.errs) != 2 || failures.errs[0] != raw || failures.errs[1] != raw {
		t.Fatalf("paths=%v errors=%v", failures.paths, failures.errs)
	}
	if len(resp.Errors) != 2 || resp.Errors[0].Message != "hidden" || resp.Errors[1].Message != "hidden" {
		t.Fatalf("unmasked errors: %v", resp.Errors)
	}
}

type fieldObserver struct{ plugins.Base }

func (fieldObserver) FieldResolveEnd(context.Context, plugins.FieldContext, error) {}

func TestFieldMetadataOnDemand(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: orderedListQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	failures := &fieldFailures{}
	prepare := func(e *Executor) resolvedField {
		return e.prepareSelectedField(t.Context(), e.Schema.Query, nil, selection{Name: "items", Alias: "rows"}, nil, nil)
	}
	lazy := New(s, []plugins.Plugin{failures})
	if got := prepare(lazy); got.fieldContext.Path != nil || !got.start.IsZero() || lazy.fieldReturnTypeNames != nil {
		t.Fatalf("successful field prepared metadata: %+v", got)
	}
	mixed := New(s, []plugins.Plugin{failures, fieldObserver{}})
	got := prepare(mixed)
	field := s.Query.Fields["items"]
	if !got.start.IsZero() || got.fieldContext.ReturnType != field.Type.Name() || mixed.fieldReturnTypeNames[field] != field.Type.Name() || !reflect.DeepEqual(got.fieldContext.Path, []string{"rows"}) {
		t.Fatalf("observer metadata: %+v", got)
	}
	traced := prepare(New(s, []plugins.Plugin{failures}, WithApolloTracing()))
	if traced.start.IsZero() || !reflect.DeepEqual(traced.fieldContext, got.fieldContext) {
		t.Fatalf("Apollo metadata: %+v", traced)
	}
}

func TestErrorOnlyPluginPreservesFieldAuthorization(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: orderedListQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	failures := &fieldFailures{}
	var path []string
	e := New(s, []plugins.Plugin{failures}, WithFieldAuthorizer(func(_ context.Context, f FieldAuthorizationContext) error {
		path = f.Path
		return errors.New("denied")
	}))
	resp := e.Execute(t.Context(), core.Request{Query: `{ rows:items { id } }`})
	if len(resp.Errors) != 1 || len(failures.errs) != 0 || !reflect.DeepEqual(path, []string{"rows"}) {
		t.Fatalf("authorization path=%v response=%v resolver errors=%v", path, resp.Errors, failures.errs)
	}
}
