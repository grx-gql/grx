package schema_test

import (
	"context"
	"strings"
	"testing"

	"github.com/grx-gql/grx/exec"
	"github.com/grx-gql/grx/schema"
)

type roadmapQuery struct{}

func (roadmapQuery) Ping(context.Context) (string, error) { return "pong", nil }

func TestRoadmapAuditBuiltSchemaSDLParses(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: roadmapQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exec.ParseSDL(schema.PrintSDL(s)); err != nil {
		t.Fatalf("printer output from built schema cannot be parsed: %v", err)
	}
}

func TestPrintSDLInputFieldLiterals(t *testing.T) {
	s, err := exec.ParseSDL(`
		enum Color { RED BLUE }
		input Palette { colors: [Color] }
		input Options {
			color: Color! = RED
			label: String = "RED"
			colors: [Color] = [RED, null, BLUE]
			palette: Palette = {colors: [BLUE]}
			single: [Color!] = BLUE
		}
		type Query { paint(options: Options): String }
	`)
	if err != nil {
		t.Fatal(err)
	}
	printed := schema.PrintSDL(s)
	for _, want := range []string{
		"color: Color! = RED", `label: String = "RED"`,
		"colors: [Color] = [RED, null, BLUE]", "palette: Palette = {colors: [BLUE]}",
		"single: [Color!] = BLUE",
	} {
		if !strings.Contains(printed, want) {
			t.Errorf("missing %q in SDL:\n%s", want, printed)
		}
	}
	restored, err := exec.ParseSDL(printed)
	if err != nil {
		t.Fatal(err)
	}
	if schema.PrintSDL(restored) != printed {
		t.Fatal("input defaults changed after round trip")
	}
}

type shade int
type paletteInput struct {
	Color shade `gql:"color,default=RED"`
}
type paletteQuery struct{}

func (paletteQuery) Color(args struct{ Input paletteInput }) shade { return args.Input.Color }

func TestPrintSDLRegisteredEnumDefault(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: paletteQuery{}, Enums: []schema.EnumConfig{{
		Type: shade(0), Name: "Color", Values: []schema.EnumValueConfig{{Name: "RED", Value: shade(1)}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if printed := schema.PrintSDL(s); !strings.Contains(printed, "color: Color = RED") {
		t.Fatalf("expected registered enum name in SDL:\n%s", printed)
	}
	color := s.Types["Color"]
	input := &schema.InputObject{TypeName: "Swatches", Fields: map[string]*schema.Field{
		"colors": {Name: "colors", Type: &schema.List{OfType: color}, DefaultValue: []shade{1, 1}},
	}}
	s.Types[input.Name()] = input
	if printed := schema.PrintSDL(s); !strings.Contains(printed, "colors: [Color] = [RED, RED]") {
		t.Fatalf("expected typed enum list in SDL:\n%s", printed)
	}
}
