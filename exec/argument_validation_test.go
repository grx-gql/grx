package exec

import (
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func literalListSelection() (selection, *schema.Field) {
	items := make([]any, 64)
	for i := range items {
		items[i] = i
	}
	typ := &schema.List{OfType: &schema.NonNull{OfType: &schema.Scalar{TypeName: "Int"}}}
	field := &schema.Field{Name: "sum", Args: []schema.InputValue{{Name: "items", Type: typ}}}
	return selection{Name: "sum", Location: core.Location{Line: 2, Column: 3}, Arguments: map[string]any{"items": items}}, field
}

func TestListArgumentValidationAllocations(t *testing.T) {
	sel, field := literalListSelection()
	allocs := testing.AllocsPerRun(100, func() {
		if errs := validateArguments(sel, field, "Query", variableScope{}); len(errs) > 0 {
			t.Fatal(errs)
		}
	})
	if allocs != 0 {
		t.Fatalf("valid list argument allocated %g times", allocs)
	}
}

func TestListArgumentValidationReportsEveryError(t *testing.T) {
	sel, field := literalListSelection()
	sel.Arguments["items"] = []any{nil, 1, "bad", variableRef{Name: "v"}}
	errs := validateArguments(sel, field, "Query", variableScope{Types: map[string]string{"v": "String"}})
	if len(errs) != 3 {
		t.Fatal(errs)
	}
	for i, want := range []string{"$v", "null", "Int"} {
		if !strings.Contains(errs[i].Error(), want) || errs[i].GraphQLLocations()[0] != sel.Location {
			t.Fatal(errs[i])
		}
	}
}

func BenchmarkLiteralListValidation(b *testing.B) {
	sel, field := literalListSelection()
	b.ReportAllocs()
	for b.Loop() {
		if errs := validateArguments(sel, field, "Query", variableScope{}); len(errs) != 0 {
			b.Fatal(errs)
		}
	}
}
