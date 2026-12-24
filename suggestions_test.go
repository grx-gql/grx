package grx_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx"
	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/exec"
	"github.com/grx-gql/grx/schema"
)

func TestHideSuggestions(t *testing.T) {
	s, err := exec.ParseSDL(`type Query { user(id: ID): User } type User { name: String } type Subscription { joined: User }`)
	if err != nil {
		t.Fatal(err)
	}
	plain := exec.New(s, nil)
	hidden := exec.New(s, nil, exec.WithHideSuggestions(), exec.WithClientErrorMasking("masked"))
	req := core.Request{Query: `{ ...F } fragment F on Query { alias: user }`}
	const message = `Field "alias" of type "User" must have a selection of subfields.`
	want := plain.Execute(t.Context(), req)
	if len(want.Errors) != 1 || want.Errors[0].Message != message+` Did you mean "alias { ... }"?` {
		t.Fatalf("default validation = %+v", want)
	}
	want.Errors[0].Message = message
	if got := hidden.Execute(t.Context(), req); !reflect.DeepEqual(got, want) {
		t.Fatalf("validation = %+v, want %+v", got, want)
	}
	if got, patches := hidden.ExecuteIncremental(t.Context(), req); !reflect.DeepEqual(got, want) || len(patches) != 0 {
		t.Fatalf("incremental validation = %+v, patches = %+v", got, patches)
	}
	if _, err := hidden.Subscribe(t.Context(), core.Request{Query: `subscription { joined }`}); err == nil || err.Error() != `Field "joined" of type "User" must have a selection of subfields.` {
		t.Fatalf("subscription validation = %v", err)
	}
	for _, query := range []string{`{ usr }`, `{ user(idd: 1) { name } }`, `{ ... on Usr { name } }`, `{ user @skp { name } }`} {
		request := core.Request{Query: query}
		got := hidden.Execute(t.Context(), request)
		if len(got.Errors) == 0 || !reflect.DeepEqual(got, plain.Execute(t.Context(), request)) || strings.Contains(got.Errors[0].Message, "Did you mean") {
			t.Errorf("%s: unexpected validation response %+v", query, got)
		}
	}
}

type suggestionQuery struct{}
type suggestionUser struct{ Name string }

func (suggestionQuery) User() *suggestionUser { return nil }

func TestHideSuggestionsHTTP(t *testing.T) {
	srv, err := grx.NewServer(grx.WithSchema(schema.Config{Query: suggestionQuery{}}), grx.WithHideSuggestions())
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, srv.GraphqlPath, strings.NewReader(`{"query":"{ user }"}`))
	req.Header.Set("Content-Type", core.MediaTypeJSON)
	req.Header.Set("Accept", core.MediaTypeGraphQLResponse)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var response core.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest || len(response.Errors) != 1 {
		t.Fatalf("status %d, response %+v", rec.Code, response)
	}
	issue := response.Errors[0]
	if !strings.HasSuffix(issue.Message, "must have a selection of subfields.") ||
		!reflect.DeepEqual(issue.Locations, []core.Location{{Line: 1, Column: 3}}) ||
		issue.Extensions["code"] != core.ErrorCodeValidationFailed || issue.Extensions["classification"] != "request" {
		t.Fatalf("validation error = %+v", issue)
	}
}

func BenchmarkMissingSubfields(b *testing.B) {
	s, err := exec.ParseSDL(`type Query { user: User } type User { name: String }`)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		e    *exec.Executor
	}{
		{"default", exec.New(s, nil)},
		{"hidden", exec.New(s, nil, exec.WithHideSuggestions())},
	} {
		b.Run(tc.name, func(b *testing.B) {
			req := core.Request{Query: "{ user }"}
			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				if got := tc.e.Execute(ctx, req); len(got.Errors) != 1 {
					b.Fatal(got)
				}
			}
		})
	}
}
