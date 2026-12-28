package exec

import (
	"context"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

type reflectionRow struct {
	ID     string `gql:"id"`
	Name   string
	Age    int
	Active bool
	Note   string
	Tags   []string
}

type reflectionQuery struct{ rows []*reflectionRow }

func (q reflectionQuery) Rows(context.Context) []*reflectionRow { return q.rows }

func BenchmarkReflectedOutput(b *testing.B) {
	rows := make([]*reflectionRow, 30)
	for i := range rows {
		rows[i] = &reflectionRow{ID: "1", Name: "Ada", Age: 35, Active: true, Tags: []string{"one", "two", "three", "four"}}
	}
	s, err := schema.Build(schema.Config{Query: reflectionQuery{rows: rows}})
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct{ name, query string }{
		{"fields", "{ rows { id name age active note } }"},
		{"lists", "{ rows { tags } }"},
		{"mixed", "{ rows { id name age active note tags } }"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			e := New(s, nil, WithDocumentCache(1))
			req := core.Request{Query: tc.query}
			b.ReportAllocs()
			for b.Loop() {
				if res := e.Execute(b.Context(), req); len(res.Errors) != 0 {
					b.Fatal(res.Errors)
				}
			}
		})
	}
}
