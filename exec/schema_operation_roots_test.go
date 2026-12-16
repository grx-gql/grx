package exec

import (
	"strings"
	"testing"

	"github.com/grx-gql/grx/schema"
)

const operationRootTypes = `
 type Query { example: Mutation }
 type Mutation { data: String }
 type Subscription { id: Int }
 type Write { save: Boolean }`

func TestExplicitSchemaRootsRoundTrip(t *testing.T) {
	source := "schema { query: Query }" + operationRootTypes
	for range 2 {
		s, err := ParseSDL(source)
		if err != nil {
			t.Fatal(err)
		}
		if s.Query != s.Types["Query"] || s.Mutation != nil || s.Subscription != nil || s.Query.Fields["example"].Type != s.Types["Mutation"] {
			t.Fatalf("unexpected roots: %s", schema.PrintSDL(s))
		}
		for _, q := range []string{"mutation {data}", "subscription {id}"} {
			bundle, err := parseDocumentBundle(q, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if errs := ValidateDocument(s, bundle, bundle.operations[0]); len(errs) == 0 {
				t.Errorf("validated undeclared operation %s", q)
			}
		}
		source = schema.PrintSDL(s)
	}
}

func TestSchemaRootExtensions(t *testing.T) {
	for _, tc := range []struct{ source, mutation, subscription string }{
		{"", "Mutation", "Subscription"},
		{"directive @marker on SCHEMA schema @marker", "Mutation", "Subscription"},
		{"extend schema {mutation: Write}", "Write", "Subscription"},
		{"schema {query: Query} extend schema {mutation: Write}", "Write", ""},
		{"extend schema {mutation: Write} schema {query: Query}", "Write", ""},
		{"extend schema {query: Query} schema {mutation: Write} extend schema {subscription: Subscription}", "Write", "Subscription"},
	} {
		s, err := ParseSDL(operationRootTypes + tc.source)
		if err != nil {
			t.Fatal(tc.source, err)
		}
		wantSub, _ := s.Types[tc.subscription].(*schema.Object)
		if s.Query != s.Types["Query"] || s.Mutation != s.Types[tc.mutation] || s.Subscription != wantSub {
			t.Errorf("unexpected roots for %q: %s", tc.source, schema.PrintSDL(s))
		}
	}
}

func TestInvalidSchemaRoots(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"schema {write: Write}", "write"},
		{"schema {query: Query query: Write}", "query"},
		{"schema {query: Query} extend schema {query: Write}", "query"},
		{"extend schema {mutation: Write} schema {query: Query mutation: Mutation}", "mutation"},
		{"extend schema {subscription: Subscription} extend schema {subscription: Subscription}", "subscription"},
		{"schema {query: Query} schema {mutation: Mutation}", "schema"},
		{"schema {query: Query mutation: Query}", "Query"},
		{"schema {query: Query mutation: Write subscription: Write}", "Write"},
		{"schema {query: Query subscription: Query}", "Query"},
		{"schema", "schema"},
		{"extend schema {}", "operation"},
		{"schema {query: Query} extend schema {mutation: Missing}", "Missing"},
		{"schema {query: Query subscription: String}", "String"},
	} {
		if _, err := ParseSDL(operationRootTypes + tc.source); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: expected error containing %q, got %v", tc.source, tc.want, err)
		}
	}
}

func TestPartialSchemaRootsRoundTrip(t *testing.T) {
	for _, source := range []string{"type Value {id:Int}", operationRootTypes + "schema {mutation: Write}"} {
		for range 2 {
			s, err := ParseSDL(source)
			if err != nil {
				t.Fatal(err)
			}
			wantMutation, _ := s.Types["Write"].(*schema.Object)
			if s.Query != nil || s.Mutation != wantMutation || s.Subscription != nil {
				t.Fatalf("unexpected roots: %s", schema.PrintSDL(s))
			}
			source = schema.PrintSDL(s)
		}
	}
}
