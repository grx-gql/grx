package exec

import (
	"context"
	"math"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/loader"
	"github.com/grx-gql/grx/schema"
)

// These local types have identical display names but distinct Go identities.
func firstCacheLabel() any {
	type label string
	return label("same")
}

func secondCacheLabel() any {
	type label string
	return label("same")
}

func TestResolverCacheSourceIdentity(t *testing.T) {
	var closures []any
	for _, n := range []int{1, 2} {
		closures = append(closures, func() int { return n })
	}
	batch, err := loader.New("rows", func(_ context.Context, keys []loader.Key) ([]loader.Result, error) {
		return make([]loader.Result, len(keys)), nil
	}, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		rows  []any
		value func(any) int
	}{
		{"closures", closures, func(v any) int { return v.(func() int)() }},
		{"named values", []any{firstCacheLabel(), secondCacheLabel()}, func(v any) int {
			if v == firstCacheLabel() {
				return 1
			}
			return 2
		}},
		{"NaN payloads", []any{math.Float64frombits(0x7ff8000000000001), math.Float64frombits(0x7ff8000000000002)}, func(v any) int { return int(math.Float64bits(v.(float64)) & 255) }},
		{"signed zero", []any{0.0, math.Copysign(0, -1)}, func(v any) int {
			if math.Signbit(v.(float64)) {
				return 2
			}
			return 1
		}},
		{"nil maps", []any{map[string]string(nil), map[string]int(nil)}, func(v any) int {
			if _, ok := v.(map[string]string); ok {
				return 1
			}
			return 2
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ParseSDL("type Query { rows:[Row!]! } type Row { n:Int! }")
			if err != nil {
				t.Fatal(err)
			}
			s.Query.Fields["rows"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return tc.rows, nil }
			s.Types["Row"].(*schema.Object).Fields["n"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) { return tc.value(p.Source), nil }
			for _, opts := range [][]ExecutorOption{
				{WithResolverCache()},
				{WithResolverCache(), WithQueryConcurrency(2)},
				{WithResolverCache(), WithLoaders([]*loader.Loader{batch}), WithQueryConcurrency(2)},
			} {
				e := New(s, nil, opts...)
				r := e.Execute(t.Context(), core.Request{Query: "{rows{n} alias:rows{n}}"})
				if got := roadmapAuditJSON(t, r.Data); got != `{"rows":[{"n":1},{"n":2}],"alias":[{"n":1},{"n":2}]}` || len(r.Errors) > 0 {
					t.Errorf("options=%d: %s errors=%v", len(opts), got, r.Errors)
				}
			}
		})
	}
}

func TestResolverCacheMapSource(t *testing.T) {
	field := &schema.Field{Name: "field"}
	source := map[string]int{"n": 1}
	first, ok := resolverCacheKey(field, source, nil)
	again, reused := resolverCacheKey(field, source, nil)
	second, distinct := resolverCacheKey(field, map[string]int{"n": 1}, nil)
	if !ok || !reused || !distinct || first != again || first == second {
		t.Fatal("map source identity lost")
	}
}
