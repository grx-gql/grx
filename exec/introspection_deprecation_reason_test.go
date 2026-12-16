package exec

import (
	"testing"

	"github.com/grx-gql/grx/core"
)

func TestIntrospectionDeprecationReasons(t *testing.T) {
	s, err := ParseSDL(`
 type Query { a: Int b: Int @deprecated c: Int @deprecated(reason: "") d: Int @deprecated(reason: "Use a") }
 input Opt { a: Int b: Int @deprecated c: Int @deprecated(reason: "") d: Int @deprecated(reason: "Use a") }
 enum Level { A B @deprecated C @deprecated(reason: "") D @deprecated(reason: "Use a") }
 `)
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil, WithDocumentCache(4))
	const want = `{"__type":{"values":[{"deprecationReason":null},{"deprecationReason":"No longer supported"},{"deprecationReason":""},{"deprecationReason":"Use a"}]}}`
	for _, tc := range []struct{ name, field string }{{"Query", "fields"}, {"Opt", "inputFields"}, {"Level", "enumValues"}} {
		q := `{__type(name:"` + tc.name + `"){values:` + tc.field + `(includeDeprecated:true){deprecationReason}}}`
		for range 2 {
			r := e.Execute(t.Context(), core.Request{Query: q})
			if got := roadmapAuditJSON(t, r.Data); got != want || len(r.Errors) != 0 {
				t.Errorf("%s: got %s errors=%+v", tc.name, got, r.Errors)
			}
		}
	}
	if s.Query.Fields["b"].DeprecationReason != nil {
		t.Fatal("introspection changed the stored field metadata")
	}
}
