package exec

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func TestUnsignedIDDefaults(t *testing.T) {
	for _, tc := range []struct {
		value   any
		literal string
	}{
		{uint(42), "42"},
		{uint8(0), "0"},
		{uint16(65535), "65535"},
		{uint32(math.MaxUint32), "4294967295"},
		{uint64(math.MaxInt64), "9223372036854775807"},
		{uint64(1 << 63), `"9223372036854775808"`},
		{uint64(math.MaxUint64), `"18446744073709551615"`},
	} {
		t.Run(tc.literal, func(t *testing.T) {
			s, err := ParseSDL("type Query { echo(id: ID): ID }")
			if err != nil {
				t.Fatal(err)
			}
			s.Query.Fields["echo"].Args[0].DefaultValue = tc.value
			if errs := schema.ValidateSchema(s); len(errs) != 0 {
				t.Fatal(errs)
			}
			req := core.Request{Query: `{__type(name:"Query"){fields{args{defaultValue}}}}`}
			want := `{"data":{"__type":{"fields":[{"args":[{"defaultValue":` + strconv.Quote(tc.literal) + `}]}]}}}`
			assertScopedVariableResponse(t, New(s, nil), req, want)
			text := schema.PrintSDL(s)
			if !strings.Contains(text, "id: ID = "+tc.literal+")") {
				t.Fatalf("missing default %s in %s", tc.literal, text)
			}
			restored, err := ParseSDL(text)
			if err != nil {
				t.Fatal(err)
			}
			assertScopedVariableResponse(t, New(restored, nil), req, want)
		})
	}
}
