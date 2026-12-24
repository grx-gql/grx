package exec

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

type literalQuery struct{ operationTokenQuery }

func (literalQuery) Echo(args struct{ Value operationToken }) operationToken {
	return args.Value
}

func (literalQuery) Defaulted(args struct {
	Value operationToken `gql:"value,default=base"`
}) string {
	return string(args.Value)
}

func tokenConfig() schema.ScalarConfig {
	return schema.ScalarConfig{
		Name: "Token", Type: operationToken(""),
		Parse: func(raw any) (any, error) {
			text, ok := raw.(string)
			if !ok {
				return nil, errors.New("expected a variable string")
			}
			return operationToken("var-" + text), nil
		},
		ParseLiteral: func(node schema.Literal) (any, error) {
			switch v := node.(type) {
			case schema.StringLiteral:
				return "quoted-" + string(v), nil
			case schema.EnumLiteral:
				return "enum-" + string(v), nil
			case schema.IntLiteral:
				return fmt.Sprint(v), nil
			case schema.ObjectLiteral:
				text, err := schema.FormatLiteral(v)
				delete(v, "inner")
				return text, err
			default:
				return nil, fmt.Errorf("invalid token %T", v)
			}
		},
		Serialize: func(value any) (any, error) {
			return "out-" + string(value.(operationToken)), nil
		},
		ValueToLiteral: func(value any) (schema.Literal, error) {
			return schema.StringLiteral(strings.TrimPrefix(string(value.(operationToken)), "var-")), nil
		},
	}
}

func TestCustomScalarLiteralAndVariablePaths(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: literalQuery{}, Scalars: []schema.ScalarConfig{tokenConfig()}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil, WithDocumentCache(4))
	for _, tc := range []struct{ query, want string }{
		{`{ echo(value: TEST) }`, `{"data":{"echo":"out-enum-TEST"}}`},
		{`{ echo(value: "TEST") }`, `{"data":{"echo":"out-quoted-TEST"}}`},
		{`{ take(value: 9223372036854775807) }`, `{"data":{"take":"9223372036854775807"}}`},
		{`{ take(value: -9223372036854775808) }`, `{"data":{"take":"-9223372036854775808"}}`},
		{`{ nested(input: {value: TOKEN}) }`, `{"data":{"nested":"enum-TOKEN"}}`},
		{`{ defaulted nested(input: {}) }`, `{"data":{"defaulted":"var-base","nested":"var-base"}}`},
		{`query($v:Token=TOKEN){take(value:$v)}`, `{"data":{"take":"enum-TOKEN"}}`},
		{`{ take(value:null) }`, `{"data":{"take":""}}`},
	} {
		assertScopedVariableResponse(t, e, core.Request{Query: tc.query}, tc.want)
	}
	for _, value := range []string{"a", "b"} {
		req := core.Request{Query: `query($v:Token!) { echo(value:$v) take(value:{inner:[$v,null,1.0,true]}) }`, Variables: map[string]any{"v": value}}
		want := fmt.Sprintf(`{"data":{"echo":"out-var-%s","take":"{inner: [\"%s\", null, 1.0, true]}"}}`, value, value)
		assertScopedVariableResponse(t, e, req, want)
	}
	for _, query := range []string{`{take(value:false)}`, `query($v:Token=false){take(value:$v)}`, `{take(value:9223372036854775808)}`} {
		got := e.Execute(t.Context(), core.Request{Query: query})
		if len(got.Errors) == 0 || got.Data != nil || len(got.Errors[0].Locations) == 0 {
			t.Fatalf("%s: invalid literal reached execution: %+v", query, got)
		}
	}
	if sdl := schema.PrintSDL(s); strings.Count(sdl, `value: Token = "base"`) != 2 {
		t.Fatalf("default values in SDL: %s", sdl)
	}
	arg := s.Query.Fields["defaulted"].Args[0]
	if got := introspectionDefaultValue(arg.Type, arg.DefaultValue); got != `"base"` {
		t.Fatalf("introspection default = %v", got)
	}
}

func TestScalarRejectsInvalidConvertedDefaults(t *testing.T) {
	config := tokenConfig()
	for _, convert := range []func(any) (schema.Literal, error){
		func(any) (schema.Literal, error) { return nil, errors.New("invalid default") },
		func(any) (schema.Literal, error) { return schema.EnumLiteral("invalid token"), nil },
		func(any) (schema.Literal, error) { return schema.BooleanLiteral(false), nil },
		func(any) (schema.Literal, error) { return schema.NullLiteral{}, nil },
	} {
		config.ValueToLiteral = convert
		if _, err := schema.Build(schema.Config{Query: literalQuery{}, Scalars: []schema.ScalarConfig{config}}); err == nil || !strings.Contains(err.Error(), "Token default") {
			t.Fatalf("expected default error with scalar name, got %v", err)
		}
	}
}

func TestCompositeLiteralVariables(t *testing.T) {
	s, err := schema.Build(schema.Config{
		Query:   literalQuery{},
		Scalars: []schema.ScalarConfig{tokenConfig()},
		Enums:   []schema.EnumConfig{{Name: "Color", Type: operationColor(""), Values: []schema.EnumValueConfig{{Name: "RED", Value: "red"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil, WithDocumentCache(16))
	for _, tc := range []struct {
		typ       string
		variables map[string]any
		want      string
	}{
		{"[Token]", map[string]any{"v": []any{"a", nil}}, `{inner: ["a", null]}`},
		{"[Token]", map[string]any{"v": [0]string{}}, `{inner: []}`},
		{"[Token]", map[string]any{"v": "single"}, `{inner: "single"}`},
		{"[[Token!]!]!", map[string]any{"v": [][]string{{"a", "b"}}}, `{inner: [["a", "b"]]}`},
		{"operationTokenInput", map[string]any{"v": map[string]any{"value": "abc"}}, `{inner: {value: "abc"}}`},
		{"operationTokenInput", map[string]any{"v": map[string]any{}}, `{inner: {}}`},
		{"operationTokenInput", map[string]any{"v": map[string]any{"value": nil}}, `{inner: {value: null}}`},
		{"Color!", map[string]any{"v": "RED"}, `{inner: RED}`},
		{"Token = OPEN", nil, `{inner: OPEN}`},
		{"Token = OPEN", map[string]any{"v": "override"}, `{inner: "override"}`},
		{"Token = OPEN", map[string]any{"v": nil}, `{inner: null}`},
		{"[Token] = [A,B]", nil, `{inner: [A, B]}`},
		{"[Token] = OPEN", nil, `{inner: OPEN}`},
		{"Token", nil, `{}`},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			req := core.Request{Query: "query($v:" + tc.typ + "){take(value:{inner:$v})}", Variables: tc.variables}
			want, err := json.Marshal(tc.want)
			if err != nil {
				t.Fatal(err)
			}
			assertScopedVariableResponse(t, e, req, `{"data":{"take":`+string(want)+`}}`)
		})
	}
}

func TestCompositeLiteralConversionError(t *testing.T) {
	config := tokenConfig()
	convert := config.ValueToLiteral
	config.ValueToLiteral = func(value any) (schema.Literal, error) {
		if value == operationToken("var-bad") {
			return nil, errors.New("invalid token")
		}
		return convert(value)
	}
	s, err := schema.Build(schema.Config{Query: literalQuery{}, Scalars: []schema.ScalarConfig{config}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil, WithDocumentCache(1))
	req := core.Request{Query: `query($v:[operationTokenInput!]!){take(value:{inner:$v})}`, Variables: map[string]any{"v": []any{map[string]any{}, map[string]any{"value": "bad"}}}}
	r := e.Execute(t.Context(), req)
	if len(r.Errors) != 1 || !strings.Contains(r.Errors[0].Message, `list item 1: input field "value": invalid token`) {
		t.Fatalf("expected error with field and index, got %+v", r)
	}
	req.Variables = map[string]any{"v": []any{}}
	assertScopedVariableResponse(t, e, req, `{"data":{"take":"{inner: []}"}}`)
}

type literalPair [2]byte
type literalPairQuery struct{}

func (literalPairQuery) Echo(args struct{ Code literalPair }) string {
	return string(args.Code[:])
}

func TestLiteralSliceToArrayLength(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: literalPairQuery{}, Scalars: []schema.ScalarConfig{{
		Name: "Pair", Type: literalPair{},
		Parse: func(raw any) (any, error) { return []byte(raw.(string)), nil },
		ParseLiteral: func(node schema.Literal) (any, error) {
			return []byte(node.(schema.StringLiteral)), nil
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil)
	short := e.Execute(t.Context(), core.Request{Query: `{ echo(code: "a") }`})
	if short.Data != nil || len(short.Errors) != 1 || short.Errors[0].Extensions["code"] != "GRAPHQL_VALIDATION_FAILED" {
		t.Fatalf("expected a validation error for a short slice, got %+v", short)
	}
	assertScopedVariableResponse(t, e, core.Request{Query: `{ echo(code: "ab") }`}, `{"data":{"echo":"ab"}}`)
}
