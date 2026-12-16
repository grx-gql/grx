package exec

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestDirectiveAnnotationsRoundTrip(t *testing.T) {
	s, err := ParseSDL(`
		extend directive @audit @tag(level: LOW)
		directive @audit(on: Boolean = true) @tag(level: HIGH) repeatable on FIELD
		directive @tag(level: Level!) repeatable on DIRECTIVE_DEFINITION
		enum Level { LOW HIGH }
		type Query { hello: String }
		extend directive @audit @deprecated(reason: "use @log")
	`)
	if err != nil {
		t.Fatal(err)
	}
	def := s.DirectiveDefinitions["audit"]
	want := []schema.AppliedDirective{
		{Name: "tag", Args: map[string]any{"level": "HIGH"}},
		{Name: "tag", Args: map[string]any{"level": "LOW"}},
		{Name: "deprecated", Args: map[string]any{"reason": "use @log"}},
	}
	if !def.IsRepeatable || !reflect.DeepEqual(def.Directives, want) {
		t.Fatalf("audit definition = %+v", def)
	}
	printed := schema.PrintSDL(s)
	if !strings.Contains(printed, `@tag(level: HIGH) @tag(level: LOW) @deprecated(reason: "use @log") repeatable on FIELD`) {
		t.Fatalf("printed SDL = %s", printed)
	}
	round, err := ParseSDL(printed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(round.DirectiveDefinitions["audit"].Directives, want) || schema.PrintSDL(round) != printed {
		t.Fatalf("round trip = %s", schema.PrintSDL(round))
	}
	e := New(round, nil)
	if resp := e.Execute(t.Context(), core.Request{Query: `{ __typename @tag(level: LOW) }`}); len(resp.Errors) != 1 || !strings.Contains(resp.Errors[0].Message, "may not be used on FIELD") {
		t.Fatalf("unexpected executable validation = %+v", resp)
	}
}

func TestInvalidDirectiveAnnotations(t *testing.T) {
	const prefix = `directive @tag(n: Int!) on DIRECTIVE_DEFINITION `
	for _, source := range []string{
		`directive @a @missing on FIELD`,
		`directive @a @tag on FIELD`,
		`directive @a @tag(n: 1, x: 1) on FIELD`,
		`directive @a @tag(n: 1, n: 2) on FIELD`,
		`directive @a @tag(n: null) on FIELD`,
		`directive @a @tag(n: "1") on FIELD`,
		`directive @a @tag(n: $n) on FIELD`,
		`directive @a @tag(n: 1) @tag(n: 2) on FIELD`,
		`directive @a @tag(n: 1) on FIELD extend directive @a @tag(n: 2)`,
		`directive @a on FIELD extend directive @a @tag(n: 1) extend directive @a @tag(n: 2)`,
		`directive @a @deprecated(reason: null) on FIELD`,
		`directive @a @skip(if: true) on FIELD`,
		`directive @a @b on FIELD directive @b on FIELD_DEFINITION`,
		`directive @a on INVALID_LOCATION`,
		`directive @a on FIELD |`,
		`directive @a on FIELD directive @a on FIELD`,
		`extend directive @a @tag(n: 1)`,
		`directive @a on FIELD extend directive @a`,
		`directive @a on FIELD extend directive @a(n: Int) @tag(n: 1)`,
		`directive @a on FIELD extend directive @a @tag(n: 1) on QUERY`,
	} {
		if _, err := ParseSDL(prefix + source); err == nil {
			t.Errorf("accepted %s", source)
		}
	}
}

func TestDirectiveAnnotationsIntrospection(t *testing.T) {
	s, err := ParseSDL(`
		directive @tag on DIRECTIVE_DEFINITION
		directive @old @deprecated on FIELD
		directive @legacy on FIELD
		extend directive @legacy @deprecated(reason: "use @tag")
		type Query { hello: String }
	`)
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil)
	resp := e.Execute(t.Context(), core.Request{Query: `{
		__schema {
			current: directives { name }
			all: directives(includeDeprecated: true) { name isDeprecated deprecationReason locations }
		}
	}`})
	if len(resp.Errors) != 0 {
		t.Fatal(resp.Errors)
	}
	var result struct {
		Schema struct {
			Current []struct{ Name string }
			All     []struct {
				Name              string
				IsDeprecated      bool
				DeprecationReason *string
				Locations         []string
			}
		} `json:"__schema"`
	}
	raw, err := json.Marshal(resp.Data)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	for _, d := range result.Schema.Current {
		if d.Name == "old" || d.Name == "legacy" {
			t.Errorf("deprecated directive returned by default: %s", d.Name)
		}
	}
	reasons := make(map[string]string)
	var tag []string
	for _, d := range result.Schema.All {
		if d.IsDeprecated && d.DeprecationReason != nil {
			reasons[d.Name] = *d.DeprecationReason
		}
		if d.Name == "tag" {
			tag = d.Locations
		}
	}
	if len(result.Schema.Current)+2 != len(result.Schema.All) || !reflect.DeepEqual(tag, []string{"DIRECTIVE_DEFINITION"}) ||
		!reflect.DeepEqual(reasons, map[string]string{"old": "No longer supported", "legacy": "use @tag"}) {
		t.Fatalf("introspection = %s", raw)
	}
	if got := e.Execute(t.Context(), core.Request{Query: `{ __schema { directives { directives { name } } } }`}); len(got.Errors) == 0 {
		t.Fatal("unexpected applied-directives introspection field")
	}
}
