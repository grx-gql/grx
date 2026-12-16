package exec

import (
	"strings"
	"testing"
)

func TestVariableDefinitionDirectivesRequireConstants(t *testing.T) {
	for _, value := range []string{"$x", "$other", "[$other]", "{a: [1, {b: $other}]}"} {
		query := "query Q($x: String = \"ok\" @first @audit(value:\n  " + value + ")) { name(arg: $x) }"
		_, err := parseDocumentBundle(query, nil, 0)
		pe, ok := err.(parseError)
		if !ok || !strings.Contains(pe.message, "constant") || len(pe.locations) != 1 {
			t.Errorf("expected a constant argument error for %s, got %v", value, err)
			continue
		}
		if loc := pe.locations[0]; loc.Line != 2 || loc.Column != 3+strings.IndexByte(value, '$') {
			t.Errorf("wrong variable location for %s: %v", value, loc)
		}
	}
}

func TestVariableDefinitionDirectiveScope(t *testing.T) {
	const query = `query First($x: Boolean!) { name @include(if: $x) }
 query Second($x: Boolean! @audit(value: {a: [true, null, ENUM, "$x"]}) @flag)
 @check(value: $x) { name @skip(if: $x) }`
	bundle, err := parseDocumentBundle(query, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	op := bundle.operations[1]
	if len(op.VariableDefinitions["x"].Directives) != 2 || len(op.VariableUses) != 2 {
		t.Fatalf("unexpected directives or variable uses: %+v", op)
	}
}
