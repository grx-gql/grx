package exec

import (
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestInterfaceFieldDeprecation(t *testing.T) {
	source := `
 directive @tag on FIELD_DEFINITION
 interface Node { id: ID! old(limit: Int = 2): String @tag @deprecated(reason: "Use id") }
 extend interface Node { past: Int @deprecated(reason: "") @tag previous: Float @deprecated }
 type Query { node: Node }
 `
	for range 2 {
		s, err := ParseSDL(source)
		if err != nil {
			t.Fatal(err)
		}
		fields := s.Types["Node"].(*schema.Interface).Fields
		if old := fields["old"]; len(old.Args) != 1 || old.Args[0].DefaultValue != 2 || len(old.Directives) != 2 || old.Directives[0].Name != "tag" {
			t.Fatalf("lost field metadata: %+v", old)
		}
		if previous := fields["previous"]; !previous.IsDeprecated || previous.DeprecationReason != nil {
			t.Fatalf("unexpected implicit reason: %+v", previous)
		}
		r := New(s, nil).Execute(t.Context(), core.Request{Query: `{__type(name:"Node"){fields{name} all:fields(includeDeprecated:true){name isDeprecated}}}`})
		const want = `{"__type":{"fields":[{"name":"id"}],"all":[{"name":"id","isDeprecated":false},{"name":"old","isDeprecated":true},{"name":"past","isDeprecated":true},{"name":"previous","isDeprecated":true}]}}`
		if got := roadmapAuditJSON(t, r.Data); got != want || len(r.Errors) != 0 {
			t.Fatalf("got %s errors=%+v", got, r.Errors)
		}
		for name, want := range map[string]string{"old": "Use id", "past": ""} {
			if reason := fields[name].DeprecationReason; reason == nil || *reason != want {
				t.Errorf("%s: expected reason %q, got %v", name, want, reason)
			}
		}
		source = schema.PrintSDL(s)
	}
}
