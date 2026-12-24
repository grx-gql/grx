package http_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grx-gql/grx/exec"
	grxhttp "github.com/grx-gql/grx/http"
	"github.com/grx-gql/grx/schema"
)

type versionedQuery struct{}

func (versionedQuery) Numbers() []int { return []int{1, 2, 3} }

func TestV17Negotiation(t *testing.T) {
	s, err := schema.Build(schema.Config{Query: versionedQuery{}})
	if err != nil {
		t.Fatal(err)
	}
	e := exec.New(s, nil)
	const modern = "multipart/mixed; incrementalSpec=v0.2"
	for _, tc := range []struct {
		accept, version string
		status          int
	}{
		{modern, "incrementalSpec=v0.2", 200},
		{"multipart/mixed", "deferSpec=20220824", 200},
		{"multipart/mixed; deferSpec=20220824", "deferSpec=20220824", 200},
		{modern + ";q=0.5, multipart/mixed;q=0.1", "incrementalSpec=v0.2", 200},
		{modern + ";q=0.5, application/json", "application/json", 200},
		{modern + ";q=0", "", 406},
		{modern + "; deferSpec=20220824", "", 406},
		{"multipart/mixed; incrementalSpec=unknown", "", 406},
		{"multipart/mixed; deferSpec=123", "", 406},
	} {
		req := postGraphQLRequest("/graphql", `{"query":"{numbers @stream(initialCount:1)}"}`)
		req.Header.Set("Accept", tc.accept)
		w := httptest.NewRecorder()
		grxhttp.New().Serve(w, req, e)
		body := w.Body.String()
		if w.Code != tc.status || !strings.Contains(w.Header().Get("Content-Type"), tc.version) {
			t.Errorf("%s %d %s %s", tc.accept, w.Code, w.Header(), body)
		}
		if tc.version == "incrementalSpec=v0.2" {
			if !strings.Contains(body, `"pending":[{"id":"0","path":["numbers"]}]`) || !strings.Contains(body, `"items":[2]`) || !strings.Contains(body, `"completed":[{"id":"0"}],"hasNext":false`) || !strings.HasSuffix(body, "-----\r\n") {
				t.Fatal(body)
			}
		} else if strings.Contains(body, `"pending"`) {
			t.Fatal(body)
		}
	}
	req := postGraphQLRequest("/graphql", `{"query":"{numbers @stream(initialCount:0)}"}`)
	req.Header.Set("Accept", modern)
	w := &incrementalFailWriter{ResponseRecorder: httptest.NewRecorder(), failAt: 2, failure: errors.New("write")}
	grxhttp.New().Serve(w, req, e)
	if w.calls != 2 || strings.HasSuffix(w.Body.String(), "-----\r\n") {
		t.Fatal(w.calls, w.Body.String())
	}
	rec := httptest.NewRecorder()
	req = postGraphQLRequest("/graphql", `{"query":"{numbers @stream(initialCount:0)}"}`)
	req.Header.Set("Accept", modern)
	grxhttp.New().Serve(rec, req, &incStubExecutor{hasInc: true})
	if rec.Code != http.StatusNotAcceptable {
		t.Fatal(rec.Code)
	}
}
