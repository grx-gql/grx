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
	"github.com/grx-gql/grx/plugins"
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

func TestSequenceNullList(t *testing.T) {
	var seq schema.Sequence[int]
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"nil", seq},
		{"pointer", &seq},
	} {
		for _, required := range []bool{false, true} {
			s := sequenceSchema(t, nil)
			field := s.Query.Fields["numbers"]
			field.Resolver = func(context.Context, schema.ResolveParams) (any, error) { return tc.value, nil }
			if required {
				field.Type = &schema.NonNull{OfType: field.Type}
			}
			e := New(s, nil)
			for _, q := range []string{"{a:numbers}", "{a:numbers @stream(initialCount:0)}", "{a:numbers @stream(initialCount:1)}"} {
				r, p := e.ExecuteIncremental(t.Context(), core.Request{Query: q})
				if len(p) != 0 || r.HasNext == nil || *r.HasNext {
					t.Fatalf("unexpected pending work %s: %+v %+v", q, r, p)
				}
				if required {
					if !r.DataNull || len(r.Errors) != 1 || r.Errors[0].Message != "non-null field resolved to null" || !reflect.DeepEqual(r.Errors[0].Path, []any{"a"}) || !reflect.DeepEqual(r.Errors[0].Locations, []core.Location{{Line: 1, Column: 2}}) {
						t.Errorf("%s %s: expected null data and one located error, got %+v", tc.name, q, r)
					}
				} else if len(r.Errors) != 0 || roadmapAuditJSON(t, r.Data) != `{"a":null}` {
					t.Errorf("%s %s: expected nullable field, got %+v", tc.name, q, r)
				}
			}
		}
	}
}

func TestSequencePrunedParent(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		want        int
	}{
		{"root", "{ numbers @stream(initialCount:1) fail }", 1},
		{"object", "{ item {numbers @stream(initialCount:1) fail} }", 1},
		{"list", "{items {numbers @stream(initialCount:1) fail}}", 2},
		{"streamed prefix", "{items @stream(initialCount:2) {numbers @stream(initialCount:1) fail}}", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ParseSDL("type Query {numbers:[Int] fail:Int! item:Item items:[Item!]} type Item {numbers:[Int] fail:Int!}")
			if err != nil {
				t.Fatal(err)
			}
			pulls, stops := 0, 0
			nums := func(context.Context, schema.ResolveParams) (any, error) {
				return schema.Sequence[int](func(yield func(int, error) bool) {
					defer func() { stops++ }()
					for i := range 2 {
						pulls++
						if !yield(i, nil) {
							return
						}
					}
				}), nil
			}
			fail := func(_ context.Context, p schema.ResolveParams) (any, error) {
				if p.Source == 1 {
					return 1, nil
				}
				return nil, nil
			}
			for _, obj := range []*schema.Object{s.Query, s.Types["Item"].(*schema.Object)} {
				obj.Fields["numbers"].Resolver = nums
				obj.Fields["fail"].Resolver = fail
			}
			s.Query.Fields["item"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return 0, nil }
			s.Query.Fields["items"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return []int{1, 0}, nil }
			e := New(s, nil)
			r, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: tc.query})
			if len(r.Errors) != 1 || len(patches) != 0 || *r.HasNext || stops != tc.want || pulls != tc.want {
				t.Fatalf("got %d pulls, %d stops, %d patches and %v errors, want %d pulls and stops, no patches and one error", pulls, stops, len(patches), r.Errors, tc.want)
			}
		})
	}
}

func TestSequenceCleanupAfterWriteFailure(t *testing.T) {
	stopped := 0
	s := sequenceSchema(t, func(yield func(int, error) bool) {
		defer func() {
			stopped++
			if stopped == 1 {
				panic("cleanup failed")
			}
		}()
		yield(1, nil)
	})
	hook := &incrementalResponseHook{}
	e := New(s, []plugins.Plugin{hook}, WithClientErrorMasking("hidden"))
	writeErr := errors.New("write failed")
	req := core.Request{Query: "{a:numbers @stream(initialCount:1) b:numbers @stream(initialCount:1)}"}
	err := e.ExecuteIncrementalStream(t.Context(), req, func(core.Response) error { return writeErr }, nil)
	if err != writeErr || stopped != 2 || hook.observed == nil || !strings.Contains(hook.observed.Error(), "cleanup failed") {
		t.Fatalf("write error %v, stopped %d producers, observed %v", err, stopped, hook.observed)
	}
}

func TestSequenceCleanupAfterRequiredItemFailure(t *testing.T) {
	s := sequenceSchema(t, func(yield func(int, error) bool) {
		defer func() { panic("cleanup failed") }()
		yield(0, errors.New("bad item"))
	})
	s.Query.Fields["numbers"].Type = &schema.List{OfType: &schema.NonNull{OfType: s.Types["Int"]}}
	for _, query := range []string{"{numbers}", "{numbers @stream(initialCount:1)}", "{numbers @stream(initialCount:0)}"} {
		hook := &incrementalResponseHook{}
		e := New(s, []plugins.Plugin{hook}, WithClientErrorMasking("hidden"))
		r, patches := e.ExecuteIncremental(t.Context(), core.Request{Query: query})
		failures := r.Errors
		for _, p := range patches {
			failures = append(failures, p.Errors...)
		}
		if len(failures) != 1 || failures[0].Message != "hidden" || !reflect.DeepEqual(failures[0].Path, []any{"numbers", 0}) || hook.observed == nil || !strings.Contains(hook.observed.Error(), "cleanup failed") {
			t.Errorf("%s: errors %+v, observed %v", query, failures, hook.observed)
		}
	}
}
