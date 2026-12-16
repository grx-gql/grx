package exec

import (
	"reflect"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

type mutableDefaultInput struct {
	Value operationJSON `gql:"value,default=base"`
}

type mutableDefaultQuery struct{}

func (mutableDefaultQuery) Change(args mutableDefaultInput) string {
	values := args.Value["values"].(operationJSONList)
	before := values[0].(string)
	values[0] = "changed"
	return before
}

func (q mutableDefaultQuery) Nested(args struct{ Input mutableDefaultInput }) string {
	return q.Change(args.Input)
}

func (mutableDefaultQuery) Inline(args struct{ Value operationJSON }) string {
	before := args.Value["value"].(string)
	args.Value["value"] = "changed"
	return before
}

func TestMutableScalarInputsAreRequestLocal(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: mutableDefaultQuery{}, Scalars: []schema.ScalarConfig{{
		Name: "JSON", Type: operationJSON{},
		Parse: func(raw any) (any, error) {
			return operationJSON{"values": operationJSONList{raw}}, nil
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil, WithDocumentCache(4))
	for _, tc := range []struct{ query, want string }{
		{`{change}`, `{"data":{"change":"base"}}`},
		{`{nested(input:{})}`, `{"data":{"nested":"base"}}`},
		{`{inline(value:{value:"original"})}`, `{"data":{"inline":"original"}}`},
		{`{one:change two:change}`, `{"data":{"one":"base","two":"base"}}`},
	} {
		t.Run(tc.query, func(t *testing.T) {
			t.Parallel()
			for range 2 {
				assertScopedVariableResponse(t, e, core.Request{Query: tc.query}, tc.want)
			}
		})
	}
}

func TestScalarSliceCopiesPreserveNamedTypes(t *testing.T) {
	type blob []byte
	type chunks []blob
	for _, input := range []chunks{nil, {}, {nil, {}, {1, 2}}} {
		value, err := coerceScalarInput("Chunks", input)
		if err != nil || !reflect.DeepEqual(value, input) {
			t.Fatalf("coerceScalarInput() = %#v, %v, want %#v", value, err, input)
		}
		if len(input) > 0 {
			value.(chunks)[2][0] = 3
			if input[2][0] != 1 {
				t.Fatal("scalar still shares its backing array")
			}
		}
	}
}
