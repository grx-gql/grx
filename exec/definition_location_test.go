package exec

import (
	"slices"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
)

func TestValidationDefinitionLocations(t *testing.T) {
	e := New(testSchemaForValidation(t), nil, WithDocumentCache(8))
	for _, tc := range []struct {
		query   string
		message string
		want    []core.Location
	}{
		{"# comment\r\n  query A { __typename }\r\n    query A { __typename }", "only one operation", []core.Location{{Line: 2, Column: 3}, {Line: 3, Column: 5}}},
		{"query A { __typename }\n  { __typename }\n   query { __typename }", "anonymous operation", []core.Location{{Line: 2, Column: 3}, {Line: 3, Column: 4}}},
		{"query A { ...F }\n  fragment F on Missing { id }", "Unknown type", []core.Location{{Line: 2, Column: 12}}},
		{"query A { ...F }\n  fragment F on String { id }", "non composite", []core.Location{{Line: 2, Column: 12}}},
		{"query A(\n  $x: String,\n    $x: String\n) { user(id:$x) {id} }", "only one variable", []core.Location{{Line: 3, Column: 6}}},
		{"query A(\n  $x: Missing\n) { __typename }", "Unknown type", []core.Location{{Line: 2, Column: 4}}},
		{"query A(\n  $x: Query\n) { __typename }", "non-input type", []core.Location{{Line: 2, Column: 4}}},
		{"query A(\n  $x: String\n) { __typename }", "never used", []core.Location{{Line: 2, Column: 4}}},
	} {
		for range 2 {
			res := e.Execute(t.Context(), core.Request{Query: tc.query, OperationName: "A"})
			var got []core.Location
			for _, err := range res.Errors {
				if strings.Contains(err.Message, tc.message) && err.Extensions["code"] == core.ErrorCodeValidationFailed {
					got = append(got, err.Locations...)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%q locations for %q = %v, want %v", tc.query, tc.message, got, tc.want)
				break
			}
		}
	}
}
