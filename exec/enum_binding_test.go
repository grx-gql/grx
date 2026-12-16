package exec

import (
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

type mappedColorInput struct {
	Value operationColor `gql:"value,default=FIRST"`
}

type mappedColorQuery struct{}

func (mappedColorQuery) Echo(args mappedColorInput) string {
	return string(args.Value)
}

func (mappedColorQuery) Nested(args struct{ Input mappedColorInput }) operationColor {
	return args.Input.Value
}

func (mappedColorQuery) Colors(args struct{ Values []operationColor }) []operationColor {
	return args.Values
}

func TestReflectedEnumMapping(t *testing.T) {
	s, err := schema.Build(schema.Config{
		Query: mappedColorQuery{},
		Enums: []schema.EnumConfig{{
			Name: "Color", Type: operationColor(""),
			Values: []schema.EnumValueConfig{
				{Name: "FIRST", Value: "SECOND"},
				{Name: "SECOND", Value: "THIRD"},
				{Name: "THIRD", Value: operationColor("last")},
				{Name: "FOURTH", Value: "private"},
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil, WithDocumentCache(10))
	r := e.Execute(t.Context(), core.Request{Query: `query($v:Color!){echo(value:$v)}`, Variables: map[string]any{"v": "private"}})
	if len(r.Errors) != 1 || r.Data != nil {
		t.Fatalf("accepted internal enum string as a public name: %+v", r)
	}
	for _, tc := range []struct {
		query string
		vars  map[string]any
		want  string
	}{
		{`{echo(value:FIRST)}`, nil, `{"data":{"echo":"SECOND"}}`},
		{`{echo(value:SECOND)}`, nil, `{"data":{"echo":"THIRD"}}`},
		{`{echo(value:FOURTH)}`, nil, `{"data":{"echo":"private"}}`},
		{`{echo(value:THIRD)}`, nil, `{"data":{"echo":"last"}}`},
		{`{echo}`, nil, `{"data":{"echo":"SECOND"}}`},
		{`query($v:Color!){echo(value:$v)}`, map[string]any{"v": "FIRST"}, `{"data":{"echo":"SECOND"}}`},
		{`query($v:Color=FIRST){echo(value:$v)}`, nil, `{"data":{"echo":"SECOND"}}`},
		{`{nested(input:{})}`, nil, `{"data":{"nested":"FIRST"}}`},
		{`query($v:mappedColorInput!){nested(input:$v)}`, map[string]any{"v": map[string]any{"value": "SECOND"}}, `{"data":{"nested":"SECOND"}}`},
		{`{colors(values:[FIRST,SECOND,THIRD])}`, nil, `{"data":{"colors":["FIRST","SECOND","THIRD"]}}`},
	} {
		t.Run(tc.query, func(t *testing.T) {
			for range 2 {
				assertScopedVariableResponse(t, e, core.Request{Query: tc.query, Variables: tc.vars}, tc.want)
			}
		})
	}
}

type plainEnumQuery struct{}

func (plainEnumQuery) Choice(args struct {
	Value string `gql:"value,default=FIRST"`
}) string {
	return args.Value
}

func TestPlainStringEnumDefault(t *testing.T) {
	s, err := schema.Build(schema.Config{
		Query: plainEnumQuery{},
		Enums: []schema.EnumConfig{{
			Name: "Choice", Type: "",
			Values: []schema.EnumValueConfig{{Name: "FIRST", Value: "SECOND"}, {Name: "SECOND", Value: "FIRST"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil)
	assertScopedVariableResponse(t, e, core.Request{Query: `{choice}`}, `{"data":{"choice":"FIRST"}}`)
}
