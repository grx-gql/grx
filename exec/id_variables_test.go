package exec

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestIDVariablesFromJSON(t *testing.T) {
	s, err := ParseSDL(`input Filter { ids: [ID!]! } type Query { ids(filter: Filter!): [ID!]! }`)
	if err != nil {
		t.Fatal(err)
	}
	s.Query.Fields["ids"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
		return p.Args["filter"].(map[string]any)["ids"], nil
	}
	e := New(s, nil, WithDocumentCache(1))
	for _, tc := range []struct{ input, want string }{
		{`[42, -7, -0, 1e3, "0008"]`, `["42","-7","0","1000","0008"]`},
		{`[9007199254740991, -9007199254740991, "9007199254740993"]`, `["9007199254740991","-9007199254740991","9007199254740993"]`},
		{`5`, `["5"]`},
	} {
		var body core.GraphQLBody
		if err := json.Unmarshal([]byte(`{"query":"query($f:Filter!){ ids(filter:$f) }","variables":{"f":{"ids":`+tc.input+`}}}`), &body); err != nil {
			t.Fatal(err)
		}
		assertScopedVariableResponse(t, e, core.Request{Query: body.Query, Variables: body.Variables}, `{"data":{"ids":`+tc.want+`}}`)
	}
}

func TestExactIntegerIDs(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  string
	}{
		{int64(math.MinInt64), "-9223372036854775808"},
		{uint64(math.MaxUint64), "18446744073709551615"},
		{"00123", "00123"},
	} {
		if got, err := coerceIDInput(tc.value); err != nil || got != tc.want {
			t.Errorf("ID %v got %v, %v", tc.value, got, err)
		}
	}
}

func TestInvalidIDNumbersStopBeforeResolution(t *testing.T) {
	s, err := ParseSDL(`type Query { echo(id: ID!): ID! }`)
	if err != nil {
		t.Fatal(err)
	}
	s.Query.Fields["echo"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
		t.Fatal("invalid ID reached resolver")
		return nil, nil
	}
	e := New(s, nil)
	for _, value := range []float64{0.5, -0.5, 1 << 53, -1 << 53, math.Inf(1), math.Inf(-1), math.NaN()} {
		r := e.Execute(t.Context(), core.Request{Query: `query($i:ID!){echo(id:$i)}`, Variables: map[string]any{"i": value}})
		if len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, `Variable "$i"`) {
			t.Errorf("ID %v gave %+v", value, r.Errors)
		}
	}
	for _, query := range []string{`{echo(id:42.0)}`, `query($i:ID=42.0){echo(id:$i)}`} {
		if r := e.Execute(t.Context(), core.Request{Query: query}); len(r.Errors) == 0 {
			t.Errorf("accepted float literal in %s", query)
		}
	}
}
