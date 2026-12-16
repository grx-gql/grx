package exec

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/loader"
	"github.com/grx-gql/grx/schema"
)

type sequenceQuery struct{ seq schema.Sequence[int] }

func (q sequenceQuery) Numbers() schema.Sequence[int] { return q.seq }

func sequenceSchema(t testing.TB, seq schema.Sequence[int]) *schema.Schema {
	t.Helper()
	s, err := schema.Build(schema.Config{Query: sequenceQuery{seq}})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Query.Fields["numbers"].Type.Name(); got != "[Int]" {
		t.Fatal(got)
	}
	return s
}

func TestSequenceDelivery(t *testing.T) {
	var produced, closed int
	s := sequenceSchema(t, func(yield func(int, error) bool) {
		defer func() { closed++ }()
		for i := range 4 {
			produced++
			var err error
			if i == 2 {
				err = errors.New("bad item")
			}
			if !yield(i, err) {
				return
			}
		}
	})
	e := New(s, nil)
	r := e.Execute(t.Context(), core.Request{Query: "{numbers}"})
	data, err := json.Marshal(r.Data)
	if err != nil || string(data) != `{"numbers":[0,1,null,3]}` || len(r.Errors) != 1 || !reflect.DeepEqual(r.Errors[0].Path, []any{"numbers", 2}) || closed != 1 {
		t.Fatal(string(data), err, r.Errors, closed)
	}
	produced = 0
	req := core.Request{Query: "{a:numbers @stream(initialCount:1)}"}
	index := 1
	err = e.ExecuteIncrementalStream(t.Context(), req, func(r core.Response) error {
		if produced != 1 || !*r.HasNext {
			t.Fatal(produced, r)
		}
		return nil
	}, func(p core.IncrementalPayload, more bool) error {
		if !more {
			if !p.IsStreamEnd() || closed != 2 {
				t.Fatal(p, closed)
			}
			return nil
		}
		if produced != index+1 || !reflect.DeepEqual(p.Path, []any{"a", index}) || (index == 2) != (len(p.Errors) == 1) || (index == 2) != (p.Items[0] == nil) {
			t.Fatal(p, produced, index)
		}
		index++
		return nil
	})
	if err != nil || index != 4 || closed != 2 {
		t.Fatal(index, closed, err)
	}
	field := s.Query.Fields["numbers"]
	field.Type = &schema.NonNull{OfType: &schema.List{OfType: &schema.NonNull{OfType: s.Types["Int"]}}}
	e = New(s, nil)
	produced = 0
	_, patches := e.ExecuteIncremental(t.Context(), req)
	if len(patches) != 2 || !patches[1].ItemsNull || produced != 3 || closed != 3 {
		t.Fatal(patches, produced, closed)
	}
	r = e.Execute(t.Context(), req)
	if !r.DataNull || len(r.Errors) != 1 || closed != 4 {
		t.Fatal(r, closed)
	}
}

func TestSequenceEarlyTermination(t *testing.T) {
	stop := errors.New("write failed")
	for _, stage := range []string{"initial", "patch", "cancel"} {
		t.Run(stage, func(t *testing.T) {
			for range 20 {
				ctx, cancel := context.WithCancel(t.Context())
				produced, closed := 0, 0
				e := New(sequenceSchema(t, func(yield func(int, error) bool) {
					defer func() { closed++ }()
					for {
						produced++
						if !yield(produced, nil) {
							return
						}
					}
				}), nil)
				err := e.ExecuteIncrementalStream(ctx, core.Request{Query: "{numbers @stream(initialCount:1)}"}, func(r core.Response) error {
					if stage == "initial" {
						return stop
					}
					if stage == "cancel" {
						cancel()
					}
					return nil
				}, func(core.IncrementalPayload, bool) error { return stop })
				cancel()
				if closed != 1 || (stage == "patch" && produced != 2) || (stage != "patch" && produced != 1) || (stage == "cancel" && !errors.Is(err, context.Canceled)) || (stage != "cancel" && !errors.Is(err, stop)) {
					t.Fatal(err, closed, produced)
				}
			}
		})
	}
}

func TestSequenceEmptyAndPanic(t *testing.T) {
	for _, seq := range []schema.Sequence[int]{nil, func(func(int, error) bool) {}} {
		e := New(sequenceSchema(t, seq), nil)
		r, p := e.ExecuteIncremental(t.Context(), core.Request{Query: "{numbers @stream(initialCount:0)}"})
		if len(p) != 0 || len(r.Errors) != 0 || *r.HasNext {
			t.Fatal(r, p)
		}
	}
	e := New(sequenceSchema(t, func(func(int, error) bool) { panic("broken producer") }), nil)
	_, p := e.ExecuteIncremental(t.Context(), core.Request{Query: "{numbers @stream(initialCount:0)}"})
	if len(p) != 1 || len(p[0].Errors) != 1 || !strings.Contains(p[0].Errors[0].Message, "broken producer") {
		t.Fatal(p)
	}
}

func TestSequenceLoaderScope(t *testing.T) {
	l, err := loader.New("names", func(_ context.Context, keys []loader.Key) ([]loader.Result, error) {
		return []loader.Result{{Value: string(keys[0])}}, nil
	}, 4)
	if err != nil {
		t.Fatal(err)
	}
	s := loaderSchema(t, l)
	s.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
		return schema.Sequence[loader.Key](func(yield func(loader.Key, error) bool) {
			if yield("a", nil) {
				yield("b", nil)
			}
		}), nil
	}
	e := New(s, nil, WithLoaders([]*loader.Loader{l}))
	r, p := e.ExecuteIncremental(t.Context(), core.Request{Query: "{users @stream(initialCount:1){name}}"})
	if len(r.Errors) != 0 || len(p) != 1 || len(p[0].Errors) != 0 {
		t.Fatal(r, p)
	}
	data, err := json.Marshal(p[0].Items)
	if err != nil || string(data) != `[{"name":"b"}]` {
		t.Fatal(err, string(data))
	}
}

func BenchmarkSequence(b *testing.B) {
	seq := func(yield func(int, error) bool) {
		for i := range 4096 {
			if !yield(i, nil) {
				return
			}
		}
	}
	e := New(sequenceSchema(b, seq), nil, WithDocumentCache(1))
	req := core.Request{Query: "{numbers @stream(initialCount:1)}"}
	stop := errors.New("first item")
	b.Run("first", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := e.ExecuteIncrementalStream(b.Context(), req, func(core.Response) error { return stop }, nil); err != stop {
				b.Fatal(err)
			}
		}
	})
	b.Run("buffered", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if r := e.Execute(b.Context(), req); len(r.Errors) > 0 {
				b.Fatal(r.Errors)
			}
		}
	})
}
