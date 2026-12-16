package exec

import (
	"strings"
	"testing"

	"github.com/grx-gql/grx/schema"
)

func TestPrintedDeprecationReasons(t *testing.T) {
	s, err := ParseSDL(`type Query { old(arg:Int):String } interface Node { old:String } input Options { old:Int } enum Color { OLD }`)
	if err != nil {
		t.Fatal(err)
	}
	for _, reason := range []string{"", "Use current", "\t\"\\\n"} {
		for _, field := range []*schema.Field{s.Query.Fields["old"], s.Types["Node"].(*schema.Interface).Fields["old"], s.Types["Options"].(*schema.InputObject).Fields["old"]} {
			field.IsDeprecated = true
			field.DeprecationReason = &reason
		}
		v := &s.Types["Color"].(*schema.Enum).Values[0]
		v.IsDeprecated = true
		v.DeprecationReason = &reason
		a := &s.Query.Fields["old"].Args[0]
		a.IsDeprecated = true
		a.DeprecationReason = &reason
		printed := schema.PrintSDL(s)
		round, err := ParseSDL(printed)
		if err != nil {
			t.Fatalf("%s: %v", printed, err)
		}
		if strings.Count(printed, "@deprecated(reason:") != 5 || strings.Count(schema.PrintSDL(round), "@deprecated") != 5 {
			t.Errorf("wrong number of explicit reasons in %s", printed)
		}
		for _, got := range []*string{
			round.Query.Fields["old"].DeprecationReason,
			round.Query.Fields["old"].Args[0].DeprecationReason,
			round.Types["Options"].(*schema.InputObject).Fields["old"].DeprecationReason,
			round.Types["Color"].(*schema.Enum).Values[0].DeprecationReason,
		} {
			if got == nil || *got != reason {
				t.Errorf("lost %q in %s", reason, printed)
				break
			}
		}
	}
}
