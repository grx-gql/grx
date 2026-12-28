package exec

import (
	"context"
	"reflect"
	"testing"

	"github.com/grx-gql/grx/schema"
)

func TestStringListSnapshots(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: listCoercionQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil)
	for _, leaf := range []schema.Type{s.Types["String"], &schema.NonNull{OfType: s.Types["String"]}} {
		for n := range 25 {
			var input []string
			want := make([]any, n)
			for i := range n {
				input = append(input, string(rune('α'+i)))
				want[i] = input[i]
			}
			got, errs := e.completeList(t.Context(), leaf, input, nil, nil, nil)
			clear(input)
			if len(errs) != 0 || !reflect.DeepEqual(got, want) {
				t.Fatalf("length %d: got %#v, errors %v", n, got, errs)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got, errs := e.completeList(ctx, s.Types["String"], []string{"a"}, nil, nil, []any{"tags"})
	if len(errs) != 1 || errs[0].Message != context.Canceled.Error() || !reflect.DeepEqual(errs[0].Path, []any{"tags"}) || len(got.([]any)) != 0 {
		t.Fatalf("canceled list: %#v, errors %v", got, errs)
	}
}

func TestStringListCustomSerializer(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: listCoercionQuery{}, Scalars: []schema.ScalarConfig{{
		Type: "", Name: "Token",
		Parse:     func(v any) (any, error) { return v, nil },
		Serialize: func(v any) (any, error) { return "token-" + v.(string), nil },
	}}})
	if err != nil {
		t.Fatal(err)
	}
	got, errs := New(s, nil).completeList(t.Context(), s.Types["Token"], []string{"a", "b"}, nil, nil, nil)
	if len(errs) != 0 || !reflect.DeepEqual(got, []any{"token-a", "token-b"}) {
		t.Fatalf("custom list: %#v, errors %v", got, errs)
	}
}

func TestStringListAllocations(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: listCoercionQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	e := New(s, nil)
	input := make([]string, 64)
	for i := range input {
		input[i] = "value"
	}
	allocs := testing.AllocsPerRun(100, func() {
		got, errs := e.completeList(t.Context(), s.Types["String"], input, nil, nil, nil)
		if len(errs) != 0 || len(got.([]any)) != len(input) {
			t.Fatalf("list: %#v, errors %v", got, errs)
		}
	})
	if allocs >= float64(len(input)) {
		t.Fatalf("expected fewer than one allocation per string, got %.0f for %d", allocs, len(input))
	}
}
