package exec

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/loader"
	"github.com/grx-gql/grx/schema"
)

func BenchmarkV17Overlap(b *testing.B) {
	for _, tc := range []struct{ name, query string }{
		{"overlap", "{users{id} ... @defer {users{name}}}"},
		{"duplicate", "{user{id} ... @defer {user{id}}}"},
		{"ordinary", "{user{id ... @defer {name}}}"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			e := protocolExecutor(b, []any{1, 2})
			req := core.Request{Query: tc.query}
			b.ReportAllocs()
			for b.Loop() {
				if err := e.ExecuteIncrementalV17(b.Context(), req, func(core.InitialV17) error { return nil }, func(core.SubsequentV17) error { return nil }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestV17SharedListSource(t *testing.T) {
	batch, err := loader.New("names", func(_ context.Context, keys []loader.Key) ([]loader.Result, error) {
		return make([]loader.Result, len(keys)), nil
	}, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, opts := range [][]ExecutorOption{nil, {WithLoaders([]*loader.Loader{batch}), WithQueryConcurrency(2)}} {
		s := protocolExecutor(t, nil).Schema
		var lists, ids, names int
		s.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
			lists++
			return []int{7, 8, 9}, nil
		}
		obj := s.Types["User"].(*schema.Object)
		obj.Fields["id"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) { ids++; return p.Source, nil }
		obj.Fields["name"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
			names++
			return strconv.Itoa(p.Source.(int)), nil
		}
		e := New(s, nil, opts...)
		req := core.Request{Query: `{ u:users{id} ...Details @defer(label:"details") } fragment Details on Query { u:users { id display:name } }`}
		err := e.ExecuteIncrementalV17(t.Context(), req, func(r core.InitialV17) error {
			if len(r.Pending) != 1 || r.Pending[0].Label != "details" || lists != 1 || ids != 3 || names != 0 {
				t.Fatalf("initial %+v calls=%d/%d/%d", r, lists, ids, names)
			}
			return nil
		}, func(f core.SubsequentV17) error {
			if len(f.Incremental) != 3 || len(f.Completed) != 1 || f.HasNext || len(f.Completed[0].Errors) > 0 {
				t.Fatal(f)
			}
			for i, p := range f.Incremental {
				if p.ID != f.Completed[0].ID || !reflect.DeepEqual(p.SubPath, []any{"u", i}) || roadmapAuditJSON(t, p.Data) != `{"display":"`+strconv.Itoa(7+i)+`"}` {
					t.Fatal(i, p)
				}
			}
			return nil
		})
		if err != nil || lists != 1 || ids != 3 || names != 3 {
			t.Fatalf("error=%v calls=%d/%d/%d", err, lists, ids, names)
		}
	}
}

func TestV17DeferredGroupFailure(t *testing.T) {
	e := protocolExecutor(t, nil)
	e.Schema.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return []int{1, 2, 3}, nil }
	name := e.Schema.Types["User"].(*schema.Object).Fields["name"]
	name.Type = &schema.NonNull{OfType: name.Type}
	calls := 0
	name.Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
		calls++
		if p.Source == 2 {
			return nil, errors.New("unavailable")
		}
		return "one", nil
	}
	req := core.Request{Query: "{users{id} ... @defer{users{name} slow}}"}
	var frames []core.SubsequentV17
	err := e.ExecuteIncrementalV17(t.Context(), req, func(core.InitialV17) error { return nil }, func(f core.SubsequentV17) error { frames = append(frames, f); return nil })
	if err != nil || calls != 2 || len(frames) != 1 || frames[0].HasNext || len(frames[0].Incremental) > 0 || len(frames[0].Completed) != 1 {
		t.Fatal(err, calls, frames)
	}
	failed := frames[0].Completed[0]
	if failed.ID != "0" || len(failed.Errors) != 1 || !reflect.DeepEqual(failed.Errors[0].Path, []any{"users", 1, "name"}) {
		t.Fatal(failed)
	}
}

func TestV17SharedStreamPrefix(t *testing.T) {
	e := protocolExecutor(t, nil)
	e.Schema.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return []int{1, 2, 3}, nil }
	req := core.Request{Query: "{users @stream(initialCount:1){id} ... @defer{users{name}}}"}
	var frames []core.SubsequentV17
	err := e.ExecuteIncrementalV17(t.Context(), req, func(r core.InitialV17) error {
		if len(r.Pending) != 2 || r.Pending[0].ID != "0" || len(r.Pending[0].Path) != 0 || !reflect.DeepEqual(r.Pending[1].Path, []any{"users"}) {
			t.Fatal(r)
		}
		return nil
	}, func(f core.SubsequentV17) error { frames = append(frames, f); return nil })
	if err != nil || len(frames) != 3 || frames[2].HasNext {
		t.Fatal(err, frames)
	}
	for i, f := range frames {
		if len(f.Incremental) != 1 {
			t.Fatal(f)
		}
		p := f.Incremental[0]
		if i == 0 {
			if p.ID != "0" || !reflect.DeepEqual(p.SubPath, []any{"users", 0}) || roadmapAuditJSON(t, p.Data) != `{"name":"one"}` {
				t.Fatal(p)
			}
		} else if p.ID != "1" || roadmapAuditJSON(t, p.Items) != `[{"id":1,"name":"one"}]` {
			t.Fatal(p)
		}
	}
}

func TestV17DeferredOrderAndNestedOnlyWork(t *testing.T) {
	e := protocolExecutor(t, nil)
	for _, tc := range []struct {
		query  string
		labels []string
	}{
		{`{user{id} ... @defer(label:"shared"){user{name}} ... @defer(label:"root"){slow}}`, []string{"shared", "root"}},
		{`{user{id} ... @defer(label:"shared"){user{name} ... @defer(label:"root"){slow}}}`, []string{"shared"}},
	} {
		var patches []string
		err := e.ExecuteIncrementalV17(t.Context(), core.Request{Query: tc.query}, func(r core.InitialV17) error {
			if len(r.Pending) != len(tc.labels) {
				t.Fatal(r)
			}
			for i, p := range r.Pending {
				if p.ID != strconv.Itoa(i) || p.Label != tc.labels[i] {
					t.Fatal(r)
				}
			}
			return nil
		}, func(f core.SubsequentV17) error {
			for _, p := range f.Incremental {
				patches = append(patches, p.ID+roadmapAuditJSON(t, p.Data))
			}
			return nil
		})
		if err != nil || !reflect.DeepEqual(patches, []string{`0{"name":"one"}`, `1{"slow":42}`}) {
			t.Fatal(err, patches)
		}
	}
}

func TestV17RetainedStreamPaths(t *testing.T) {
	e := protocolExecutor(t, []any{"bad", 1, "bad", 2})
	e.Schema.Query.Fields["numbers"].Type = &schema.List{OfType: e.Schema.Types["Int"]}
	e.Schema.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return []int{1, 2, 3}, nil }
	var paths [][]any
	var failures []core.Error
	req := core.Request{Query: "{a:numbers @stream(initialCount:0) b:users @stream(initialCount:0){id ... @defer{name}}}"}
	err := e.ExecuteIncrementalV17(t.Context(), req, func(r core.InitialV17) error {
		for _, p := range r.Pending {
			paths = append(paths, p.Path)
		}
		return nil
	}, func(f core.SubsequentV17) error {
		for _, p := range f.Pending {
			paths = append(paths, p.Path)
		}
		for _, p := range f.Incremental {
			failures = append(failures, p.Errors...)
		}
		return nil
	})
	if err != nil || !reflect.DeepEqual(paths, [][]any{{"a"}, {"b"}, {"b", 0}, {"b", 1}, {"b", 2}}) {
		t.Fatal(err, paths)
	}
	if len(failures) != 2 || !reflect.DeepEqual(failures[0].Path, []any{"a", 0}) || !reflect.DeepEqual(failures[1].Path, []any{"a", 2}) {
		t.Fatal(failures)
	}
}

func BenchmarkV17SiblingGroups(b *testing.B) {
	e := protocolExecutor(b, nil)
	req := core.Request{Query: "{... @defer{users{name}} ... @defer{users{id}}}"}
	b.ReportAllocs()
	for b.Loop() {
		if err := e.ExecuteIncrementalV17(b.Context(), req, func(core.InitialV17) error { return nil }, func(core.SubsequentV17) error { return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

func TestV17SiblingFailureKeepsSharedSource(t *testing.T) {
	for _, failBoth := range []bool{false, true} {
		e := protocolExecutor(t, nil)
		fields := e.Schema.Types["User"].(*schema.Object).Fields
		name := fields["name"]
		name.Type = &schema.NonNull{OfType: name.Type}
		names, users := 0, 0
		name.Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
			names++
			if p.Source == 2 {
				return nil, errors.New("bad name")
			}
			return "one", nil
		}
		e.Schema.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { users++; return []int{1, 2, 3}, nil }
		other := "id"
		if failBoth {
			other = "name"
		}
		q := core.Request{Query: "{... @defer {users{name}} ... @defer{users{" + other + "}}}"}
		var patches []core.PatchV17
		var completed []core.CompletedV17
		err := e.ExecuteIncrementalV17(t.Context(), q, func(r core.InitialV17) error {
			if len(r.Pending) != 2 || users != 0 {
				t.Fatal(r, users)
			}
			return nil
		}, func(f core.SubsequentV17) error {
			patches = append(patches, f.Incremental...)
			completed = append(completed, f.Completed...)
			return nil
		})
		if err != nil || users != 1 || names != 2 || len(completed) != 2 {
			t.Fatal(err, users, names, completed)
		}
		for i, c := range completed {
			if i == 1 && !failBoth {
				if len(c.Errors) != 0 {
					t.Fatal(c)
				}
				continue
			}
			if len(c.Errors) != 1 || !reflect.DeepEqual(c.Errors[0].Path, []any{"users", 1, "name"}) {
				t.Fatal(c)
			}
		}
		if failBoth {
			if len(patches) != 0 {
				t.Fatal(patches)
			}
		} else if len(patches) != 4 || patches[0].ID != "1" || roadmapAuditJSON(t, patches[0].Data) != `{"users":[{},{},{}]}` {
			t.Fatal(patches)
		}
	}
}

func TestV17SiblingOnlyNestedStreamsAreDiscarded(t *testing.T) {
	e := protocolExecutor(t, []any{1, 2, 3})
	e.Schema.Query.Fields["slow"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return nil, errors.New("failed") }
	req := core.Request{Query: "{... @defer{numbers @stream(initialCount:1) a:slow} ... @defer{numbers @stream(initialCount:1) b:slow}}"}
	var completed int
	err := e.ExecuteIncrementalV17(t.Context(), req, func(r core.InitialV17) error {
		if len(r.Pending) != 2 {
			t.Fatal(r)
		}
		return nil
	}, func(f core.SubsequentV17) error {
		if len(f.Pending)+len(f.Incremental) != 0 {
			t.Fatalf("unannounced work %+v", f)
		}
		for _, c := range f.Completed {
			if len(c.Errors) != 1 {
				t.Fatal(c)
			}
			completed++
		}
		return nil
	})
	if err != nil || completed != 2 {
		t.Fatal(err, completed)
	}
}

func TestV17SiblingNullParent(t *testing.T) {
	e := protocolExecutor(t, nil)
	obj := e.Schema.Types["User"].(*schema.Object)
	e.Schema.Query.Fields["users"].Type = &schema.List{OfType: obj}
	e.Schema.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return []int{1, 2}, nil }
	obj.Fields["id"].Type = &schema.NonNull{OfType: obj.Fields["id"].Type}
	obj.Fields["id"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
		if p.Source == 1 {
			return nil, nil
		}
		return p.Source, nil
	}
	var seen []int
	obj.Fields["name"].Resolver = func(_ context.Context, p schema.ResolveParams) (any, error) {
		seen = append(seen, p.Source.(int))
		return "ok", nil
	}
	req := core.Request{Query: "{users{id} ... @defer{users{name}} ... @defer{users{name}}}"}
	err := e.ExecuteIncrementalV17(t.Context(), req, func(r core.InitialV17) error {
		if len(r.Pending) != 2 || len(r.Errors) != 1 {
			t.Fatal(r)
		}
		return nil
	}, func(f core.SubsequentV17) error { return nil })
	if err != nil || !reflect.DeepEqual(seen, []int{2}) {
		t.Fatal(err, seen)
	}
}
