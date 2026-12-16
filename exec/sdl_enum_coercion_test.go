package exec

import (
	"context"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestSDLEnumCoercion(t *testing.T) {
	s, err := ParseSDL(`
		extend enum Color { BLUE }
		type Query { take(value:Color=BLUE): Color }
		enum Color { RED }
		extend enum Color { GREEN @deprecated(reason:"old") }
	`)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	field := s.Query.Fields["take"]
	field.Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
		calls++
		return p.Args["value"], nil
	}
	e := New(s, nil, WithDocumentCache(6))
	for range 2 {
		for _, tc := range []struct {
			query string
			vars  map[string]any
			want  string
		}{
			{`{take(value:RED)}`, nil, `{"data":{"take":"RED"}}`},
			{`{take}`, nil, `{"data":{"take":"BLUE"}}`},
			{`query($v:Color!){take(value:$v)}`, map[string]any{"v": "GREEN"}, `{"data":{"take":"GREEN"}}`},
			{`query($v:Color=BLUE){take(value:$v)}`, nil, `{"data":{"take":"BLUE"}}`},
			{`{take(value:null)}`, nil, `{"data":{"take":null}}`},
		} {
			assertScopedVariableResponse(t, e, core.Request{Query: tc.query, Variables: tc.vars}, tc.want)
		}
	}
	before := calls
	for _, v := range []any{"UNKNOWN", "red", 1, nil} {
		r := e.Execute(t.Context(), core.Request{Query: `query($v:Color!){take(value:$v)}`, Variables: map[string]any{"v": v}})
		if len(r.Errors) == 0 || calls != before {
			t.Fatalf("invalid input %v reached resolver: %+v", v, r)
		}
	}
	field.Resolver = func(context.Context, schema.ResolveParams) (any, error) { return "UNKNOWN", nil }
	if r := e.Execute(t.Context(), core.Request{Query: `{take}`}); len(r.Errors) != 1 || responseObject(t, r.Data)["take"] != nil {
		t.Fatalf("invalid result: %+v", r)
	}
}
