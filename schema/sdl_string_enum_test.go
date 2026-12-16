package schema_test

import (
	"strings"
	"testing"

	"github.com/grx-gql/grx/exec"
	"github.com/grx-gql/grx/schema"
)

type ink string
type inkOptions struct {
	Color ink `gql:"color,default=FIRST,nonNull"`
}
type inkQuery struct{}

func (inkQuery) Paint(args struct {
	Color   ink `gql:"color,default=FIRST"`
	Options inkOptions
}) ink {
	return args.Color
}

func TestPrintSDLStringBackedEnumDefaults(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: inkQuery{}, Enums: []schema.EnumConfig{{
		Type: ink(""), Name: "Ink",
		Values: []schema.EnumValueConfig{
			{Name: "FIRST", Value: "SECOND"},
			{Name: "SECOND", Value: "internal"},
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	options := s.Types["inkOptions"].(*schema.InputObject)
	options.Fields["inks"] = &schema.Field{Name: "inks", Type: &schema.List{OfType: s.Types["Ink"]}, DefaultValue: []string{"SECOND", "internal"}}
	printed := schema.PrintSDL(s)
	for _, want := range []string{"color: Ink = FIRST", "color: Ink! = FIRST", "inks: [Ink] = [FIRST, SECOND]"} {
		if !strings.Contains(printed, want) {
			t.Errorf("missing %q in SDL:\n%s", want, printed)
		}
	}
	restored, err := exec.ParseSDL(printed)
	if err != nil {
		t.Fatal(err)
	}
	if again := schema.PrintSDL(restored); again != printed {
		t.Fatalf("defaults changed on round trip:\n%s", again)
	}
}
