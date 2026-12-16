package exec

import (
	"strings"
	"testing"
)

func TestIncrementalLabelsAcrossDocument(t *testing.T) {
	s := builtinDirSchema(t)
	for _, tc := range []struct {
		name, query string
		duplicates  int
	}{
		{"operations", `query A { items @stream(label:"a") }
			query B { ... @defer(label:"a") { items } }`, 1},
		{"shared fragment", `query A { ...F } query B { ...F }
			fragment F on Query { items @stream(label:"one") }`, 0},
		{"repeated spread", `query A { ...F ...F } query B { ...F }
			fragment F on Query {
				a:items @stream(label:"x")
				b:items @stream(label:"x")
			}`, 1},
		{"distinct fragments", `query A { ...F ...G }
			fragment F on Query { a:items @stream(label:"x") }
			fragment G on Query { b:items @stream(label:"x") }`, 1},
		{"empty string", `{ a:items @stream(label:"") b:items @stream(label:"") }`, 1},
		{"no label", `{ a:items @stream b:items @stream }`, 0},
		{"disabled", `{ ... @defer(label:"same",if:false) { a:items } b:items @stream(label:"same") }`, 1},
		{"nested", `{ a:items @stream(label:"a") ... @defer(label:"b") { b:items @stream(label:"a") } }`, 1},
		{"case sensitive", `{ a:items @stream(label:"a") b:items @stream(label:"A") }`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle, err := parseDocumentBundle(tc.query, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			errs := ValidateDocument(s, bundle, bundle.operations[0])
			if len(errs) != tc.duplicates {
				t.Fatalf("got %v, want %d duplicate label errors", errs, tc.duplicates)
			}
			for _, err := range errs {
				locs := err.GraphQLLocations()
				if !strings.Contains(err.Error(), "must be unique") || len(locs) != 2 || locs[0] == locs[1] {
					t.Fatalf("expected both label locations, got %v at %v", err, locs)
				}
			}
		})
	}
}
