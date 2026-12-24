package schema

import (
	"reflect"
	"testing"
)

func TestSchemaTypeHelpersAndResolution(t *testing.T) {
	scalar := &Scalar{TypeName: "Custom", serializeFn: func(v any) (any, error) { return "x", nil }}
	if scalar.Kind() != ScalarKind || scalar.Name() != "Custom" {
		t.Fatalf("scalar metadata mismatch")
	}
	if got, err := scalar.Serialize(1); err != nil || got != "x" {
		t.Fatalf("scalar serialize = %#v %v", got, err)
	}

	list := &List{OfType: scalar}
	nonNull := &NonNull{OfType: list}
	if list.Name() != "[Custom]" || list.Kind() != ListKind || nonNull.Name() != "[Custom]!" || nonNull.Kind() != NonNullKind {
		t.Fatalf("wrapped type names: %s %s", list.Name(), nonNull.Name())
	}

	obj := &Object{TypeName: "CoverUser", goType: reflect.TypeOf(coverUser{})}
	if obj.Kind() != ObjectKind || obj.ReflectType() != reflect.TypeOf(coverUser{}) {
		t.Fatalf("object metadata mismatch")
	}
	iface := &Interface{TypeName: "Node", PossibleTypes: []*Object{obj}}
	union := &Union{TypeName: "Search", Types: []*Object{obj}}
	if iface.Name() != "Node" || iface.Kind() != InterfaceKind || union.Name() != "Search" || union.Kind() != UnionKind {
		t.Fatal("abstract metadata mismatch")
	}
	if resolved, err := iface.Resolve(coverUser{}); err != nil || resolved != obj {
		t.Fatalf("interface resolve = %#v %v", resolved, err)
	}
	if resolved, err := union.Resolve(&coverUser{}); err != nil || resolved != obj {
		t.Fatalf("union resolve = %#v %v", resolved, err)
	}
	if _, err := union.Resolve(struct{}{}); err == nil {
		t.Fatal("expected unknown possible type")
	}

	input := &InputObject{TypeName: "CoverInput"}
	if input.Name() != "CoverInput" || input.Kind() != InputObjectKind {
		t.Fatal("input metadata mismatch")
	}
}

func TestEnumValueKeys(t *testing.T) {
	type code int
	pinned := code(7)
	values := map[any]string{
		enumValueKey(&pinned):          "PINNED",
		enumValueKey(code(7)):          "CODE",
		enumValueKey(7):                "INT",
		enumValueKey([]int{7}):         "LIST",
		enumValueKey("[]int:[]int{7}"): "STRING",
	}
	if len(values) != 5 || values[enumValueKey([]int{7})] != "LIST" {
		t.Fatalf("enum keys = %#v", values)
	}
	enum := &Enum{nameByValue: values}
	if name, err := enum.Serialize(&pinned); err != nil || name != "PINNED" {
		t.Fatalf("registered pointer = %v %v", name, err)
	}
}

func TestEnumParseSerializeBranches(t *testing.T) {
	enum := &Enum{
		TypeName: "Role",
		valueByName: map[string]any{
			"ADMIN": coverAdmin,
		},
		nameByValue: map[any]string{
			enumValueKey(coverAdmin): "ADMIN",
		},
	}
	if parsed, err := enum.Parse("ADMIN"); err != nil || parsed != coverAdmin {
		t.Fatalf("parse string = %#v %v", parsed, err)
	}
	if parsed, err := enum.Parse(coverAdmin); err != nil || parsed != coverAdmin {
		t.Fatalf("parse value = %#v %v", parsed, err)
	}
	if _, err := enum.Parse("USER"); err == nil {
		t.Fatal("expected invalid enum input")
	}
	if serialized, err := enum.Serialize(coverAdmin); err != nil || serialized != "ADMIN" {
		t.Fatalf("serialize = %#v %v", serialized, err)
	}
	var absent *coverRole
	if got, err := enum.Serialize(&absent); err != nil || got != nil {
		t.Fatalf("absent role = %#v %v", got, err)
	}
	invalid := coverRole("MISSING")
	if _, err := enum.Serialize(&invalid); err == nil {
		t.Fatal("expected invalid enum pointer error")
	}
	if _, err := enum.Serialize("USER"); err == nil {
		t.Fatal("expected invalid enum output")
	}
}
