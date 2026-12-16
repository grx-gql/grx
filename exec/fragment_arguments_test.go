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

	skipped := core.Request{
		Query: `query($v:String="x") { a:child @skip(if:true) {...F(v:$v)} b:child {...F(v:"kept") @defer(label:"later")} }
fragment F($v:String!) on Child {echo(value:$v)}`,
		Variables: map[string]any{"v": nil},
	}
	initial, patches := e.ExecuteIncremental(t.Context(), skipped)
	if len(initial.Errors) != 0 || len(patches) != 1 || patches[0].Label != "later" || len(patches[0].Errors) != 0 {
		t.Fatal(initial, patches)
	}
	data, err := json.Marshal([]any{initial.Data, patches[0].Data})
	if err != nil || string(data) != `[{"b":{}},{"echo":"kept"}]` {
		t.Fatal(string(data), err)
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

func TestFragmentInputsAreIsolated(t *testing.T) {
	parses := 0
	s, err := schema.Build(schema.Config{Query: operationMutableJSONQuery{}, Scalars: []schema.ScalarConfig{{
		Name: "JSON", Type: operationJSON{}, Parse: func(raw any) (any, error) {
			parses++
			return operationJSON{"child": operationJSON{"values": operationJSONList{raw.(map[string]any)["value"]}}}, nil
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	const leaf = `fragment Leaf($v:JSON!) on Query { first:change(value:$v) second:read(value:$v) }`
	for _, limit := range []int{1, 2} {
		e := New(s, nil, WithExperimentalFragmentArguments(), WithDocumentCache(3), WithQueryConcurrency(limit))
		for _, query := range []string{
			`query Q($input:JSON!){...Leaf(v:$input)} ` + leaf,
			`query Q($input:JSON!){...Parent(input:$input)} fragment Parent($input:JSON!) on Query {...Leaf(v:$input)} ` + leaf,
		} {
			for _, value := range []string{"original", "again"} {
				before := parses
				req := core.Request{Query: query, Variables: map[string]any{"input": map[string]any{"value": value}}}
				assertScopedVariableResponse(t, e, req, `{"data":{"first":"`+value+`","second":"`+value+`"}}`)
				if parses != before+1 {
					t.Fatalf("expected one parse per operation, got %d", parses-before)
				}
			}
		}
	}
}

func TestFragmentForwardedContainers(t *testing.T) {
	s, err := ParseSDL("input Box { values:[String] } type Query { touch(box:Box):String }")
	if err != nil {
		t.Fatal(err)
	}
	s.Query.Fields["touch"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
		list := p.Args["box"].(map[string]any)["values"].([]any)
		before := list[0]
		list[0] = "changed"
		return before, nil
	}
	e := New(s, nil, WithExperimentalFragmentArguments(), WithDocumentCache(3))
	const leaf = ` fragment F($box:Box) on Query { a:touch(box:$box) b:touch(box:$box) }`
	for _, q := range []string{
		`query($v:[String]){...F(box:{values:$v})}` + leaf,
		`query($v:[String]){...P(items:$v)} fragment P($items:[String]) on Query {...F(box:{values:$items})}` + leaf,
	} {
		input := []any{"initial"}
		assertScopedVariableResponse(t, e, core.Request{Query: q, Variables: map[string]any{"v": input}}, `{"data":{"a":"initial","b":"initial"}}`)
		if input[0] != "initial" {
			t.Fatalf("caller input changed: %v", input)
		}
	}
}

func TestFragmentDirectiveScopes(t *testing.T) {
	s, err := ParseSDL("directive @audit(flag:Boolean!) on FRAGMENT_DEFINITION type Query { echo(value:String):String }")
	if err != nil {
		t.Fatal(err)
	}
	s.Query.Fields["echo"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return "ok", nil }
	e := New(s, nil, WithExperimentalFragmentArguments(), WithDocumentCache(8))
	for _, tc := range []struct {
		q       string
		invalid bool
	}{
		{`query {...F(v:"wrong")} fragment F($v:String!) on Query @audit(flag:$v) {echo}`, true},
		{`query($v:String!) {global:echo(value:$v) ...F(v:true)} fragment F($v:Boolean!) on Query @audit(flag:$v) {echo}`, false},
		{`query {...F} fragment F($v:Boolean=true) on Query @audit(flag:$v) {echo}`, false},
		{`query {...F(v:true)} fragment F($v:Boolean) on Query @audit(flag:$v) {echo}`, true},
		{`query($flag:String!){...F(v:"x")} fragment F($v:String!) on Query @audit(flag:$flag) {echo(value:$v)}`, true},
	} {
		r := e.Execute(t.Context(), core.Request{Query: tc.q, Variables: map[string]any{"v": "ok", "flag": "s"}})
		if tc.invalid {
			if r.Data != nil || len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, `expecting type "Boolean!"`) || len(r.Errors[0].Locations) == 0 {
				t.Errorf("%s: expected located type error, got %+v", tc.q, r)
			}
		} else if len(r.Errors) != 0 || r.Data == nil {
			t.Errorf("%s: unexpected response %+v", tc.q, r)
		}
	}
}

func TestFragmentRequiredDefaultDistinguishesNull(t *testing.T) {
	e := scopedVariableExecutor(t, WithExperimentalFragmentArguments(), WithDocumentCache(1))
	const query = `query($v:String){...F(v:$v)} fragment F($v:String!="default") on Query {echo(value:$v)}`
	assertScopedVariableResponse(t, e, core.Request{Query: query}, `{"data":{"echo":"default"}}`)
	r := e.Execute(t.Context(), core.Request{Query: query, Variables: map[string]any{"v": nil}})
	if r.Data != nil || len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, "expects non-null argument") {
		t.Fatal(r)
	}
	assertScopedVariableResponse(t, e, core.Request{Query: query, Variables: map[string]any{"v": "supplied"}}, `{"data":{"echo":"supplied"}}`)
}

func TestFragmentExcludedBindings(t *testing.T) {
	const op = `query($v:String="V",$condition:Boolean!){keep:echo `
	const leaf = ` } fragment F($v:String!) on Query {echo(value:$v)}`
	for _, query := range []string{
		op + `...F(v:$v) @skip(if:$condition)` + leaf,
		op + `... @skip(if:$condition) {...F(v:$v)}` + leaf,
		op + `...Parent(hide:$condition)` + leaf + ` fragment Parent($hide:Boolean!) on Query {...F(v:$v) @skip(if:$hide)}`,
		op + `...Parent(hide:$condition)` + leaf + ` fragment Parent($hide:Boolean!) on Query {... @skip(if:$hide) {...F(v:$v)}}`,
	} {
		e := scopedVariableExecutor(t, WithExperimentalFragmentArguments(), WithDocumentCache(1))
		for _, directive := range []string{"skip", "include"} {
			q := strings.ReplaceAll(query, "@skip", "@"+directive)
			exclude := directive == "skip"
			skipped := core.Request{Query: q, Variables: map[string]any{"condition": exclude, "v": nil}}
			assertScopedVariableResponse(t, e, skipped, `{"data":{"keep":"field-default"}}`)
			assertScopedVariableResponse(t, e, core.Request{Query: q, Variables: map[string]any{"condition": !exclude}}, `{"data":{"keep":"field-default","echo":"V"}}`)
			r := e.Execute(t.Context(), core.Request{Query: q, Variables: map[string]any{"condition": !exclude, "v": nil}})
			if r.Data != nil || len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, "expects non-null argument") {
				t.Fatalf("%s: expected required argument error, got %+v", q, r)
			}
			assertScopedVariableResponse(t, e, skipped, `{"data":{"keep":"field-default"}}`)
		}
	}
}

func TestFragmentExcludedValidation(t *testing.T) {
	e := scopedVariableExecutor(t, WithExperimentalFragmentArguments(), WithMaxSelectionCount(2))
	for _, tc := range []struct{ query, want string }{
		{`{...F @skip(if:true)} fragment F($v:String!) on Query {echo(value:$v)}`, "Missing required argument"},
		{`{...F(v:"x") @skip(if:true)} fragment F($v:String!) on Query {...G(v:$v)} fragment G($v:String!) on Query {echo(value:$v)}`, "selection count 3 exceeds limit of 2"},
	} {
		r := e.Execute(t.Context(), core.Request{Query: tc.query})
		if len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, tc.want) {
			t.Errorf("%s: expected %q, got %+v", tc.query, tc.want, r)
		}
	}
}
