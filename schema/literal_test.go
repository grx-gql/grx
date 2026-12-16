package schema

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestScalarListFieldDefaults(t *testing.T) {
	type code int
	scalar := &Scalar{TypeName: "Code", ValueToLiteral: func(v any) (Literal, error) {
		id, ok := v.(code)
		if !ok {
			return nil, fmt.Errorf("expected code, got %T", v)
		}
		return StringLiteral(fmt.Sprintf("x%d", id)), nil
	}}
	field := &Field{Name: "codes", Type: &List{OfType: scalar}}
	for _, tc := range []struct {
		value any
		want  string
	}{
		{[]code{1, 2}, `["x1", "x2"]`},
		{[1]code{3}, `["x3"]`},
		{[]any{code(4), nil}, `["x4", null]`},
		{code(5), `"x5"`},
		{[]code{}, "[]"},
	} {
		field.DefaultValue = tc.value
		if got := strings.TrimSpace(formatField(field, true, nil)); got != "codes: [Code] = "+tc.want {
			t.Errorf("%T printed as %q, want default %s", tc.value, got, tc.want)
		}
	}
}

func TestLiteralFormat(t *testing.T) {
	node := ObjectLiteral{"z": ListLiteral{IntLiteral(math.MinInt64), FloatLiteral(1), BooleanLiteral(true), NullLiteral{}, EnumLiteral("VALID_1")}, "a": StringLiteral("a\n\"")}
	want := `{a: "a\n\"", z: [-9223372036854775808, 1.0, true, null, VALID_1]}`
	if got, err := FormatLiteral(node); err != nil || got != want {
		t.Fatalf("got %q, %v", got, err)
	}
	cyclic := ObjectLiteral{}
	cyclic["self"] = cyclic
	list := make(ListLiteral, 1)
	list[0] = list
	for _, node := range []Literal{cyclic, list, nil, EnumLiteral("true"), EnumLiteral("false"), EnumLiteral("null"), EnumLiteral(""), ObjectLiteral{"1": NullLiteral{}}, ListLiteral{FloatLiteral(math.Inf(1))}, ObjectLiteral{"nan": FloatLiteral(math.NaN())}, StringLiteral("\xff")} {
		if _, err := FormatLiteral(node); err == nil {
			t.Errorf("accepted invalid %T", node)
		}
	}
}

func TestValidateScalarDefaults(t *testing.T) {
	for _, tc := range []struct {
		name      string
		good, bad any
	}{
		{"Int", int64(math.MaxInt32), int64(math.MaxInt32) + 1}, {"Int", int32(math.MinInt32), 1.1},
		{"Float", float32(2.5), math.Inf(-1)}, {"Float", 2, math.NaN()}, {"ID", uint64(1), false}, {"String", "hello", 3}, {"Boolean", true, "false"},
	} {
		typ := &List{OfType: &NonNull{OfType: &Scalar{TypeName: tc.name}}}
		arg := InputValue{Name: "arg", Type: typ, DefaultValue: []any{tc.good}}
		if errs := validateInputValue("Query.field", arg); len(errs) != 0 {
			t.Fatal(errs)
		}
		for _, value := range []any{tc.bad, nil} {
			arg.DefaultValue = []any{tc.good, value}
			if errs := validateInputValue("Query.field", arg); len(errs) != 1 || !strings.Contains(errs[0].Message, "Query.field.arg: item 1") {
				t.Fatalf("%s invalid default %v: %v", tc.name, value, errs)
			}
		}
	}
}
