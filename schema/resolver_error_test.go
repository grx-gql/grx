package schema

import (
	"context"
	"testing"
)

type resolverCode int

func (resolverCode) Error() string { return "code error" }

type resolverFailure struct{ reason string }

func (e resolverFailure) Error() string { return e.reason }

type resolverProblems []string

func (resolverProblems) Error() string { return "problems" }

type resolverErrorQuery struct{}

func (resolverErrorQuery) Zero() (string, resolverCode) { return "discard", 0 }
func (resolverErrorQuery) Failure(ctx context.Context, args struct{ Reason string }) (string, resolverFailure) {
	return "discard", resolverFailure{args.Reason}
}
func (resolverErrorQuery) Pointer(args struct{ Fail bool }) (string, *resolverCode) {
	if args.Fail {
		code := resolverCode(7)
		return "discard", &code
	}
	return "ok", nil
}
func (resolverErrorQuery) Problems(context.Context) (string, resolverProblems) { return "ok", nil }
func (resolverErrorQuery) Wrapped() (string, error)                            { return "discard", (*resolverCode)(nil) }

func TestConcreteResolverErrors(t *testing.T) {
	s, err := Build(Config{Query: resolverErrorQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		args   map[string]any
		result any
		err    error
	}{
		{"zero", nil, nil, resolverCode(0)},
		{"failure", map[string]any{"reason": "failed"}, nil, resolverFailure{"failed"}},
		{"pointer", nil, "ok", nil},
		{"problems", nil, "ok", nil},
		{"wrapped", nil, nil, (*resolverCode)(nil)},
	} {
		got, err := s.Query.Fields[tc.name].Resolver(t.Context(), ResolveParams{Args: tc.args})
		if got != tc.result || err != tc.err {
			t.Fatalf("%s returned (%#v, %#v), want (%#v, %#v)", tc.name, got, err, tc.result, tc.err)
		}
	}
	got, err := s.Query.Fields["pointer"].Resolver(t.Context(), ResolveParams{Args: map[string]any{"fail": true}})
	if code, ok := err.(*resolverCode); got != nil || !ok || code == nil || *code != 7 {
		t.Fatalf("pointer returned (%#v, %#v)", got, err)
	}
}
