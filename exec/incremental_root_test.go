package exec

import (
	"context"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestIncrementalRootFragments(t *testing.T) {
	s, err := ParseSDL(`
		type Query { values: [String] }
		type Mutation { values: [String], update: Result }
		type Subscription { values: [String] }
		type Result { values: [String] }
	`)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	s.Mutation.Fields["values"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
		calls++
		return []string{"one"}, nil
	}
	e := New(s, nil)
	for _, q := range []string{
		`mutation { ... on Mutation { values @stream } }`,
		`mutation { ...F ...F } fragment F on Mutation { ...G } fragment G on Mutation { values @stream }`,
		`mutation { ...F } fragment F on Mutation { ... @defer { values } }`,
		`mutation { ... { ...F @defer } } fragment F on Mutation { values }`,
		`subscription { ... on Subscription { ...F } } fragment F on Subscription { values @stream }`,
		`subscription { ...F } fragment F on Subscription { ... @defer { values } }`,
	} {
		res := e.Execute(t.Context(), core.Request{Query: q})
		if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, "may not be used on root fields") ||
			res.Errors[0].Extensions["code"] != core.ErrorCodeValidationFailed || len(res.Errors[0].Locations) != 1 {
			t.Errorf("%s: expected a single located root validation error, got %v", q, res.Errors)
		}
	}
	if calls != 0 {
		t.Errorf("invalid mutations called resolver %d times", calls)
	}
	events, err := e.Subscribe(t.Context(), core.Request{Query: `subscription { ...F } fragment F on Subscription { values @stream }`})
	if events != nil || err == nil || !strings.Contains(err.Error(), "@stream may not be used on root fields") {
		t.Fatalf("subscription setup returned %v, %v", events, err)
	}
	for _, q := range []string{
		`query { ...Q } fragment Q on Query { values @stream }`,
		`mutation { ...M } fragment M on Mutation { update { ... @defer { values @stream } } }`,
		`mutation { ...M } fragment M on Mutation { values @stream(if:false) }`,
	} {
		bundle, err := parseDocumentBundle(q, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if errs := ValidateDocument(s, bundle, bundle.operations[0]); len(errs) != 0 {
			t.Errorf("%s: %v", q, errs)
		}
	}
	for _, q := range []string{
		`mutation { ...Missing }`,
		`mutation { ...F } fragment F on Mutation { values ...F }`,
	} {
		res := e.Execute(t.Context(), core.Request{Query: q})
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != core.ErrorCodeValidationFailed {
			t.Errorf("%s: %v", q, res.Errors)
		}
	}
}
