package exec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

func protocolExecutor(t testing.TB, numbers []any) *Executor {
	t.Helper()
	s, err := ParseSDL("type Query { users:[User!]! user:User numbers:[Int!] slow:Int! } type User { id:Int name:String }")
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]any{"users": []int{1}, "user": 1, "slow": 42, "numbers": numbers} {
		s.Query.Fields[name].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return value, nil }
	}
	for name, value := range map[string]any{"id": 1, "name": "one"} {
		s.Types["User"].(*schema.Object).Fields[name].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return value, nil }
	}
	return New(s, nil, WithDocumentCache(4))
}

// Fixtures generated with graphql@17.0.0 experimentalExecuteIncrementally.
// GraphQL.js can batch synchronous patches. Compare the same ordered events
// across frames, checking the ID lifecycle at each transport boundary.
func TestV17ReferenceFixtures(t *testing.T) {
	raw, err := os.ReadFile("testdata/graphql17.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Source string
		Frames []json.RawMessage
	}
	if err := json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != 16 {
		t.Fatal(len(fixtures))
	}
	e := protocolExecutor(t, []any{1, 2})
	for _, fixture := range fixtures {
		t.Run(fixture.Source, func(t *testing.T) {
			var expected, initial any
			if err := json.Unmarshal(fixture.Frames[0], &expected); err != nil {
				t.Fatal(err)
			}
			live := map[string]bool{}
			onInitial := func(r core.InitialV17) error {
				raw, err := json.Marshal(r)
				if err != nil {
					return err
				}
				if err := json.Unmarshal(raw, &initial); err != nil {
					return err
				}
				if !reflect.DeepEqual(initial, expected) {
					t.Fatalf("initial=%s want %s", raw, fixture.Frames[0])
				}
				for _, p := range r.Pending {
					live[p.ID] = true
				}
				return nil
			}
			var got core.SubsequentV17
			err := e.ExecuteIncrementalV17(t.Context(), core.Request{Query: fixture.Source}, onInitial, func(f core.SubsequentV17) error {
				for _, p := range f.Pending {
					if _, exists := live[p.ID]; exists {
						t.Fatal("reused ID", p)
					}
					live[p.ID] = true
				}
				for _, p := range f.Incremental {
					if !live[p.ID] {
						t.Fatal("unannounced ID", p)
					}
				}
				for _, c := range f.Completed {
					if !live[c.ID] {
						t.Fatal("duplicate completion", c)
					}
					live[c.ID] = false
				}
				more := false
				for _, active := range live {
					more = more || active
				}
				if more != f.HasNext {
					t.Fatal(f)
				}
				got.Pending = append(got.Pending, f.Pending...)
				got.Incremental = append(got.Incremental, f.Incremental...)
				got.Completed = append(got.Completed, f.Completed...)
				got.HasNext = f.HasNext
				return nil
			})
			if err != nil || initial == nil {
				t.Fatal(err, initial)
			}
			if len(fixture.Frames) == 1 {
				if len(live) > 0 {
					t.Fatal(live)
				}
				return
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var actual, want any
			if err := json.Unmarshal(raw, &actual); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(fixture.Frames[1], &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, want) {
				t.Fatalf("got %s want %s", raw, fixture.Frames[1])
			}
		})
	}
}

func TestV17StreamFailure(t *testing.T) {
	e := protocolExecutor(t, []any{1, 2, nil, 4})
	var frames []core.SubsequentV17
	req := core.Request{Query: `{a:numbers @stream(initialCount:1) ... @defer {slow}}`}
	err := e.ExecuteIncrementalV17(t.Context(), req, func(r core.InitialV17) error {
		if len(r.Pending) != 2 || !r.HasNext {
			t.Fatal(r)
		}
		return nil
	}, func(f core.SubsequentV17) error { frames = append(frames, f); return nil })
	if err != nil || len(frames) != 3 || frames[2].HasNext {
		t.Fatal(err, frames)
	}
	last := frames[2]
	if len(last.Completed) != 1 || len(last.Incremental) != 0 || len(last.Completed[0].Errors) != 1 || !reflect.DeepEqual(last.Completed[0].Errors[0].Path, []any{"a", 2}) {
		t.Fatal(last)
	}
	if len(frames[1].Completed) > 0 || frames[1].Incremental[0].ID != last.Completed[0].ID {
		t.Fatal(frames)
	}
}

func TestV17StopsOnCancellationAndWriteFailure(t *testing.T) {
	e := protocolExecutor(t, []any{1, 2, 3})
	stop := errors.New("write")
	for _, stage := range []string{"initial", "subsequent", "cancel"} {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		err := e.ExecuteIncrementalV17(ctx, core.Request{Query: "{numbers @stream(initialCount:0)}"}, func(core.InitialV17) error {
			if stage == "initial" {
				return stop
			}
			if stage == "cancel" {
				cancel()
			}
			return nil
		}, func(core.SubsequentV17) error { calls++; return stop })
		cancel()
		if stage == "cancel" {
			if !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		} else if err != stop {
			t.Fatal(err)
		}
		if (stage == "subsequent" && calls != 1) || (stage != "subsequent" && calls != 0) {
			t.Fatal(stage, calls)
		}
	}
}

func TestLegacyStreamAfterV17(t *testing.T) {
	e := protocolExecutor(t, []any{1, 2, 3})
	req := core.Request{Query: "{numbers @stream(initialCount:0)}"}
	for range 3 {
		err := e.ExecuteIncrementalV17(t.Context(), req, func(core.InitialV17) error { return nil }, func(core.SubsequentV17) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		initial, patches := e.ExecuteIncremental(t.Context(), req)
		if len(initial.Errors) != 0 || len(patches) != 3 {
			t.Fatalf("legacy stream returned %+v, patches=%+v", initial, patches)
		}
		for i, patch := range patches {
			if !reflect.DeepEqual(patch.Items, []any{i + 1}) {
				t.Fatalf("legacy patch %d = %+v", i, patch)
			}
		}
	}
}

func BenchmarkV17Stream(b *testing.B) {
	e := protocolExecutor(b, []any{1, 2, 3})
	req := core.Request{Query: "{numbers @stream(initialCount:0)}"}
	b.ReportAllocs()
	for b.Loop() {
		if err := e.ExecuteIncrementalV17(b.Context(), req, func(core.InitialV17) error { return nil }, func(core.SubsequentV17) error { return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

func TestV17NullAndRequestErrors(t *testing.T) {
	e := protocolExecutor(t, []any{nil, 2})
	e.Schema.Query.Fields["slow"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return nil, errors.New("required") }
	for _, q := range []string{"{numbers @stream(initialCount:1)}", "{slow numbers @stream(initialCount:0)}", "{unknown}"} {
		var initial core.InitialV17
		err := e.ExecuteIncrementalV17(t.Context(), core.Request{Query: q}, func(r core.InitialV17) error { initial = r; return nil }, func(core.SubsequentV17) error { t.Fatal("unexpected patch"); return nil })
		if err != nil || len(initial.Errors) != 1 || initial.HasNext || len(initial.Pending) > 0 {
			t.Fatal(q, err, initial)
		}
	}
	var frame core.SubsequentV17
	err := e.ExecuteIncrementalV17(t.Context(), core.Request{Query: "{... @defer {slow}}"}, func(r core.InitialV17) error { return nil }, func(f core.SubsequentV17) error { frame = f; return nil })
	if err != nil || len(frame.Completed) != 1 || len(frame.Completed[0].Errors) != 1 || len(frame.Incremental) != 0 || frame.HasNext {
		t.Fatal(err, frame)
	}
}

func TestV17NullableStreamAndNestedIDs(t *testing.T) {
	e := protocolExecutor(t, []any{nil, 2})
	e.Schema.Query.Fields["numbers"].Type = &schema.List{OfType: e.Schema.Types["Int"]}
	e.Schema.Query.Fields["users"].Resolver = func(context.Context, schema.ResolveParams) (any, error) { return []int{1, 2}, nil }
	var ids []string
	err := e.ExecuteIncrementalV17(t.Context(), core.Request{Query: "{numbers @stream(initialCount:0) users @stream(initialCount:0){id ... @defer {name}}}"}, func(r core.InitialV17) error {
		if len(r.Pending) != 2 {
			t.Fatal(r)
		}
		return nil
	}, func(f core.SubsequentV17) error {
		for _, p := range f.Incremental {
			ids = append(ids, p.ID)
		}
		return nil
	})
	if err != nil || !reflect.DeepEqual(ids, []string{"0", "0", "1", "1", "2", "3"}) {
		t.Fatal(err, ids)
	}
}
