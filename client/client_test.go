package client_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grx-gql/grx"
	"github.com/grx-gql/grx/client"
	"github.com/grx-gql/grx/core"
	subscriptiongraph "github.com/grx-gql/grx/examples/subscriptions/graph"
	"github.com/grx-gql/grx/pubsub/memory"
)

func TestClientExecQueryAgainstServer(t *testing.T) {
	bus := memory.New()
	t.Cleanup(func() { _ = bus.Close() })

	srv, err := grx.NewServer(
		grx.WithSchema(subscriptiongraph.Schema(bus)),
	)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	c := client.New(ts.URL + srv.GraphqlPath)
	req := client.Request{
		Query: `query Q($id: String!) { user(id: $id) { id name } }`,
		Variables: map[string]any{
			"id": "user_42",
		},
	}
	gql, err := c.Exec(context.Background(), &req)
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if len(gql.Errors) != 0 {
		t.Fatalf("unexpected errors: %#v", gql.Errors)
	}
	data, ok := gql.Data.(map[string]any)
	if !ok {
		t.Fatalf("expected data object, got %T", gql.Data)
	}
	user, ok := data["user"].(map[string]any)
	if !ok {
		t.Fatalf("expected user object, got %T", data["user"])
	}
	if user["id"] != "user_42" || user["name"] != "Ada Lovelace" {
		t.Fatalf("unexpected user: %#v", user)
	}
}

func TestClientExecNilRequest(t *testing.T) {
	c := client.New("http://example.com/graphql")
	_, err := c.Exec(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for nil request")
	}
}

func TestClientSkipsCanceledRequests(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithDeadline(t.Context(), time.Unix(1, 0))
	defer stop()
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("sent a canceled request")
		return nil, errors.New("unexpected request")
	})
	c := client.New("http://example.com/graphql", client.WithHTTPClient(&http.Client{Transport: transport}))
	// An unencodable variable makes any attempt to marshal the request observable.
	req := &client.Request{Query: "{ ok }", Variables: map[string]any{"value": make(chan int)}}
	var missing context.Context
	if _, err := c.PostGraphQL(missing, nil); err == nil {
		t.Fatal("expected nil context error")
	}
	for _, ctx := range []context.Context{canceled, expired} {
		if _, err := c.Exec(ctx, req); !errors.Is(err, ctx.Err()) {
			t.Errorf("Exec error = %v, want %v", err, ctx.Err())
		}
		if _, err := c.PostGraphQL(ctx, []byte(`{"query":"{ ok }"}`)); !errors.Is(err, ctx.Err()) {
			t.Errorf("PostGraphQL error = %v, want %v", err, ctx.Err())
		}
	}
}

type optionBody struct {
	io.Reader
	closes   int
	closeErr error
}

func (b *optionBody) Close() error {
	b.closes++
	return b.closeErr
}

func TestClientStopsAfterCancelingOption(t *testing.T) {
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("sent request canceled by an option")
		return nil, errors.New("unexpected request")
	})
	c := client.New("http://example.com/graphql", client.WithHTTPClient(&http.Client{Transport: transport}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	body := &optionBody{Reader: strings.NewReader("{}")}
	_, err := c.Exec(ctx, &client.Request{Query: "{ ok }"}, func(r *http.Request) {
		r.Body = body
		cancel()
	}, func(*http.Request) { t.Error("ran option after cancellation") })
	if !errors.Is(err, context.Canceled) || body.closes != 1 {
		t.Fatalf("Exec error %v, body closed %d times", err, body.closes)
	}

	expired, stop := context.WithDeadline(t.Context(), time.Unix(1, 0))
	defer stop()
	closeErr := errors.New("close failed")
	replacement := &optionBody{Reader: strings.NewReader("{}"), closeErr: closeErr}
	_, err = c.PostGraphQL(t.Context(), nil, func(r *http.Request) {
		*r = *r.WithContext(expired)
		r.Body = replacement
	})
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, closeErr) || replacement.closes != 1 {
		t.Fatalf("PostGraphQL error %v, body closed %d times", err, replacement.closes)
	}

	caller, abort := context.WithCancel(t.Context())
	defer abort()
	_, err = c.PostGraphQL(caller, nil, func(r *http.Request) {
		*r = *r.WithContext(t.Context())
		r.Body = nil
		abort()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("lost caller cancellation: %v", err)
	}
}

func TestClientRequestHeaderOption(t *testing.T) {
	var saw string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw = r.Header.Get("X-Test")
		w.Header().Set("Content-Type", core.MediaTypeJSON)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"ok":true}}`))
	}))
	t.Cleanup(ts.Close)

	c := client.New(ts.URL)
	req := client.Request{Query: `{ __typename }`}
	_, err := c.Exec(context.Background(), &req, client.WithRequestHeader("X-Test", "alpha"))
	if err != nil {
		t.Fatal(err)
	}
	if saw != "alpha" {
		t.Fatalf("X-Test = %q", saw)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestClientExecResponseEnvelope(t *testing.T) {
	for _, tc := range []struct {
		name              string
		status            int
		body              string
		wantErr           string
		wantGraphQLErrors int
	}{
		{"gateway failure", 503, `{"message":"unavailable"}`, "http 503", 0},
		{"gateway text", 502, `{"data":"maintenance"}`, "http 502", 0},
		{"boolean data", 200, `{"data":false}`, "object or null", 0},
		{"numeric data", 200, `{"data":0}`, "object or null", 0},
		{"array data", 200, `{"data":[]}`, "object or null", 0},
		{"invalid partial", 200, `{"data":[{}],"errors":[{"message":"failed"}]}`, "object or null", 0},
		{"empty selection", 200, `{"data":{}}`, "", 0},
		{"nested lists", 200, `{"data":{"values":[0,false,null,"text",{}]}}`, "", 0},
		{"null data", 200, `{"data":null}`, "", 0},
		{"empty object", 200, `{}`, "http 200", 0},
		{"null body", 200, `null`, "http 200", 0},
		{"empty errors", 200, `{"errors":[]}`, "http 200", 0},
		{"trailing object", 200, `{"data":{}}{}`, "http 200", 0},
		{"request error", 400, `{"errors":[{"message":"invalid query"}]}`, "", 1},
		{"partial", 200, `{"data":{"name":null},"errors":[{"message":"failed"}]}`, "", 1},
		{"root error", 200, `{"data":null,"errors":[{"message":"failed"}]}`, "", 1},
		{"patch", 200, `{"incremental":[{"items":[1]}],"hasNext":true}`, "", 0},
		{"complete", 200, `{"hasNext":false}`, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			c := client.New("http://example.com/graphql", client.WithHTTPClient(&http.Client{Transport: transport}))
			resp, err := c.Exec(t.Context(), &client.Request{Query: `{ name }`})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
				}
			} else if err != nil || len(resp.Errors) != tc.wantGraphQLErrors {
				t.Fatalf("response = %#v, error = %v", resp, err)
			}
		})
	}
}

func TestClientOptionsAndErrorBranches(t *testing.T) {
	var sawAccept string
	httpClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		sawAccept = req.Header.Get("Accept")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"data":{"ok":true}}`)),
		}, nil
	})}

	c := client.New(" http://example.com/graphql ", client.WithHTTPClient(httpClient), client.WithAccept(""))
	resp, err := c.Exec(context.Background(), &client.Request{Query: `{ ok }`})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if resp.Data == nil {
		t.Fatal("expected data")
	}
	if sawAccept != client.DefaultAccept {
		t.Fatalf("accept = %q", sawAccept)
	}

	empty := client.New(" ")
	if _, err := empty.PostGraphQL(context.Background(), []byte(`{}`)); err == nil {
		t.Fatal("expected empty URL error")
	}

	badJSONClient := client.New("http://example.com/graphql", client.WithHTTPClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`not-json`))}, nil
	})}))
	if _, err := badJSONClient.Exec(context.Background(), &client.Request{Query: `{ ok }`}); err == nil {
		t.Fatal("expected decode error")
	}

	failingClient := client.New("http://example.com/graphql", client.WithHTTPClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("network failed")
	})}))
	if _, err := failingClient.Exec(context.Background(), &client.Request{Query: `{ ok }`}); err == nil {
		t.Fatal("expected transport error")
	}
}
