package exec

import (
	"context"
	"encoding/json"

	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestMultilineFragmentSpreadLocation(t *testing.T) {
	e := scopedVariableExecutor(t, WithExperimentalFragmentArguments())
	req := core.Request{Query: `query A($x:String) {
  ...F(
    unknown:$x
  )
}
fragment F($v:String) on Query { echo(value:$v) }`}
	res := e.Execute(t.Context(), req)
	for _, err := range res.Errors {
		if strings.Contains(err.Message, "Unknown argument") {
			want := core.Location{Line: 2, Column: 6}
			if len(err.Locations) != 1 || err.Locations[0] != want {
				t.Fatalf("spread locations %v, want %v", err.Locations, want)
			}
			return
		}
	}
	t.Fatalf("missing spread argument error: %v", res.Errors)
}

func TestFragmentArgumentScopes(t *testing.T) {
	e := scopedVariableExecutor(t, WithExperimentalFragmentArguments(), WithDocumentCache(4))
	const shared = `fragment Leaf($text:String="D") on Query { local:echo(value:$text) global:echo(value:$v) }
 fragment Parent($v:String) on Query { ...Leaf(text:$v) }
 query Q($v:String="G",$input:String){...Parent(v:$input)}`
	printed, err := e.PrintDocument(shared)
	if err != nil || !strings.Contains(printed, "...Leaf(text: $v)") || !strings.Contains(printed, `fragment Leaf($text: String = "D")`) {
		t.Fatal(printed, err)
	}
	if twice, err := e.PrintDocument(printed); err != nil || printed != twice {
		t.Fatal(twice, err)
	}
	for _, q := range []string{shared, printed} {
		for _, tc := range []struct {
			vars map[string]any
			want string
		}{
			{nil, `{"data":{"local":"D","global":"G"}}`},
			{map[string]any{"input": "X", "v": "Y"}, `{"data":{"local":"X","global":"Y"}}`},
			{map[string]any{"input": nil}, `{"data":{"local":null,"global":"G"}}`},
		} {
			assertScopedVariableResponse(t, e, core.Request{Query: q, Variables: tc.vars}, tc.want)
		}
	}
	assertScopedVariableResponse(t, e, core.Request{Query: `fragment F($v:String!) on Query{nested(input:{value:$v}) values(input:[$v,"z"])} query { ...F(v:"a") ...F(v:"a") }`}, `{"data":{"nested":"a","values":["a","z"]}}`)
	assertScopedVariableResponse(t, e, core.Request{Query: `fragment F($v:String) on Query{echo(value:$v)} query { ...F }`}, `{"data":{"echo":"field-default"}}`)
	if _, err := scopedVariableExecutor(t).PrintDocument(shared); err == nil {
		t.Fatal("accepted disabled syntax")
	}
}

func TestFragmentArgumentValidation(t *testing.T) {
	e := scopedVariableExecutor(t, WithExperimentalFragmentArguments())
	const f = `fragment F($v:String!) on Query{echo(value:$v)} `
	for _, q := range []string{
		f + `{...F}`, f + `{...F(v:1)}`, f + `{...F(v:null)}`, f + `{...F(x:"x")}`, f + `{...F(v:"x",v:"y")}`, f + `{...F(v:$missing)}`,
		f + `query($input:String){...F(v:$input)}`, f + `{...F(v:"x") ...F(v:"y")}`,
		`fragment F($v:Query) on Query {echo(value:$v)} query {...F}`,
		`fragment F($v:Missing) on Query {echo(value:$v)} query {...F(v:1)}`,
		`fragment F($v:String=42) on Query {echo(value:$v)} query {...F}`,
		`fragment F($v:String,$v:String) on Query {echo(value:$v)} query {...F}`,
		`fragment F($v:String) on Query {echo} query {...F}`,
		`fragment F($v:String) on Query {echo(value:$v) ...F} query {...F}`,
		`fragment F on Query {echo} query {...F(v:"x")}`,
		`fragment F($v:String) on Query {echo(value:$v) ...G} fragment G on Query {echo(value:$v)} query {...F}`,
		`fragment F($v:String) on Query {echo @skip(if:$v)} query {...F}`,
	} {
		r := e.Execute(t.Context(), core.Request{Query: q})
		if r.Data != nil || len(r.Errors) == 0 || len(r.Errors[0].Locations) == 0 {
			t.Errorf("accepted %s: %+v", q, r)
		}
	}
}

func TestFragmentArgumentIncremental(t *testing.T) {
	s, err := ParseSDL("type Query { child:Child } type Child { echo(value:String!):String }")
	if err != nil {
		t.Fatal(err)
	}
	s.Query.Fields["child"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return true, nil }
	s.Types["Child"].(*schema.Object).Fields["echo"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) { return p.Args["value"], nil }
	e := New(s, nil, WithExperimentalFragmentArguments(), WithDocumentCache(2))
	req := core.Request{Query: `fragment F($v:String!, $show:Boolean!=true) on Child {echo(value:$v) @include(if:$show)}
 query { a:child {...F(v:"first")} b:child {...F(v:"second") @defer(label:"later")} }`}
	if !e.HasIncrementalDirectives(req) {
		t.Fatal("defer not detected", e.Execute(t.Context(), req).Errors)
	}
	for range 2 {
		r, p := e.ExecuteIncremental(t.Context(), req)
		if len(r.Errors) != 0 || len(p) != 1 || p[0].Label != "later" {
			t.Fatal(r, p)
		}
		data, err := json.Marshal([]any{r.Data, p[0].Data})
		if err != nil || string(data) != `[{"a":{"echo":"first"},"b":{}},{"echo":"second"}]` {
			t.Fatal(string(data), err)
		}
	}
}

func TestFragmentStreamAndPrint(t *testing.T) {
	e := scopedVariableExecutor(t, WithExperimentalFragmentArguments())
	q := `fragment F($count:Int! = 1) on Query { values(input:["a","b"]) @stream(initialCount:$count) } query {...F}`
	printed, err := e.PrintDocument(q)
	if err != nil {
		t.Fatal(err)
	}
	initial, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: printed})
	if len(initial.Errors) > 0 || len(patches) != 1 || patches[0].Items[0] != "b" {
		t.Fatal(printed, initial, patches)
	}
	if _, err := e.PrintDocument(`{echo(value:"bad)}`); err == nil {
		t.Fatal("accepted invalid string")
	}
	if _, err := scopedVariableExecutor(t).PrintDocument(`{...F(v:1)} fragment F on Query {echo}`); err == nil {
		t.Fatal("accepted disabled spread")
	}
}
