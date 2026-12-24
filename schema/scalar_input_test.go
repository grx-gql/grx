package schema

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type scalarInputToken string
type scalarInputQuery struct{}

func (scalarInputQuery) Token() scalarInputToken { return "ok" }

func TestScalarParsePreservesRegisteredGoTypeAndErrors(t *testing.T) {
	sentinel := errors.New("bad input")
	for _, tc := range []struct {
		name       string
		value      any
		parseError error
		want       any
		wantError  bool
	}{
		{"typed", scalarInputToken("typed"), nil, scalarInputToken("typed"), false},
		{"convertible", "raw", nil, scalarInputToken("raw"), false},
		{"null", nil, nil, nil, false},
		{"error", nil, sentinel, nil, true},
		{"incompatible", make(chan int), nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Build(Config{Query: scalarInputQuery{}, Scalars: []ScalarConfig{{Type: scalarInputToken(""), Name: "Token", Parse: func(any) (any, error) { return tc.value, tc.parseError }}}})
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Types["Token"].(*Scalar).Parse("input")
			if (err != nil) != tc.wantError || (!tc.wantError && got != tc.want) {
				t.Fatalf("got%#v error=%v", got, err)
			}
			if tc.parseError != nil && !errors.Is(err, sentinel) {
				t.Fatalf("parser error lost: %v", err)
			}
		})
	}
	scalar := &Scalar{TypeName: "String"}
	if got, err := scalar.Parse("unchanged"); err != nil || got != "unchanged" {
		t.Fatalf("unregistered scalar parse=%v err=%v", got, err)
	}
}

type scalarPair [2]byte
type pairQuery struct{}

func (pairQuery) Pair(args struct{ Code scalarPair }) string {
	return string(args.Code[:])
}

func TestCustomScalarBinding(t *testing.T) {
	sentinel := errors.New("invalid pair")
	s, err := Build(Config{Query: pairQuery{}, Scalars: []ScalarConfig{{
		Name: "Pair", Type: scalarPair{}, Parse: func(raw any) (any, error) {
			switch raw {
			case "absent":
				return nil, nil
			case "invalid":
				return nil, sentinel
			case "empty":
				return []byte(nil), nil
			case "short":
				return []byte{'a'}, nil
			case "wrong":
				return []uint16{1, 2}, nil
			case "valid":
				return []byte{'a', 'b'}, nil
			case "long":
				return []byte{'x', 'y', 'z'}, nil
			default:
				t.Fatalf("unexpected parse of %T", raw)
				return nil, sentinel
			}
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	resolve := s.Query.Fields["pair"].Resolver
	pair := s.Types["Pair"].(*Scalar)
	if got, err := pair.Parse("valid"); err != nil || got != (scalarPair{'a', 'b'}) {
		t.Fatalf("pair conversion = %v, %v", got, err)
	}
	for _, input := range []string{"empty", "short", "wrong"} {
		if got, err := pair.Parse(input); err == nil || !strings.Contains(err.Error(), "Pair") {
			t.Fatalf("expected Pair conversion error for %s, got %v, %v", input, got, err)
		}
	}
	for _, tc := range []struct {
		name  string
		input any
		want  string
	}{
		{"converted", "valid", "ab"},
		{"prefix", "long", "xy"},
		{"typed", scalarPair{'c', 'd'}, "cd"},
		{"absent", "absent", ""},
		{"empty", "empty", ""},
		{"short", "short", ""},
		{"wrong", "wrong", ""},
		{"invalid", "invalid", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolve(context.Background(), ResolveParams{Args: map[string]any{"code": tc.input}})
			if tc.want != "" {
				if err != nil || got != tc.want {
					t.Fatalf("got %v, %v", got, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), `argument "code"`) {
				t.Fatalf("expected argument error, got %v, %v", got, err)
			}
			if tc.name == "invalid" && !errors.Is(err, sentinel) {
				t.Fatalf("missing parser error: %v", err)
			}
		})
	}
}

type pairDefaultQuery struct{}

func (pairDefaultQuery) Pair(args struct {
	Code scalarPair `gql:"code,default=a"`
}) string {
	return string(args.Code[:])
}

func TestShortScalarDefaultFailsSchemaBuild(t *testing.T) {
	_, err := Build(Config{Query: pairDefaultQuery{}, Scalars: []ScalarConfig{{
		Name: "Pair", Type: scalarPair{}, Parse: func(raw any) (any, error) { return []byte(raw.(string)), nil },
	}}})
	if err == nil || !strings.Contains(err.Error(), "scalar Pair") || !strings.Contains(err.Error(), "Code default") {
		t.Fatalf("expected Pair default error for Code, got %v", err)
	}
}
