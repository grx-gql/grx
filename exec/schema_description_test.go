package exec

import (
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestSchemaDescriptionRoundTrip(t *testing.T) {
	for _, tc := range []struct{ description, want string }{
		{"", "null"},
		{`""`, `""`},
		{`"Public store API"`, `"Public store API"`},
		{`"""First
    second
  """`, `"First\nsecond"`},
		{`"🌍 \"quoted\"\\\n\u0000"`, `"🌍 \"quoted\"\\\n\u0000"`},
	} {
		source := `directive @tag on SCHEMA
  "Object" type Query { id: ID! }
  type Write { save: Boolean }
  ` + tc.description + ` schema @tag { query: Query }
  extend schema { mutation: Write }`
		for range 2 {
			s, err := ParseSDL(source)
			if err != nil {
				t.Fatal(err)
			}
			e := New(s, nil, WithDocumentCache(1))
			req := core.Request{Query: `{__schema { description queryType {name} mutationType {name} }}`}
			want := `{"__schema":{"description":` + tc.want + `,"queryType":{"name":"Query"},"mutationType":{"name":"Write"}}}`
			for range 2 {
				r := e.Execute(t.Context(), req)
				if got := roadmapAuditJSON(t, r.Data); got != want || len(r.Errors) != 0 {
					t.Fatalf("description %q: got %s, want %s, errors: %v", tc.description, got, want, r.Errors)
				}
			}
			source = schema.PrintSDL(s)
		}
	}
}
