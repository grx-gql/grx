package schema

import (
	"math"
	"strings"
	"testing"
)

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
