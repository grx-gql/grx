package exec_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/exec"
	"github.com/grx-gql/grx/schema"
)

func TestSubscriptionEventNullPropagation(t *testing.T) {
	for _, tc := range []struct {
		fieldType string
		wantData  string
	}{
		{"String!", "null"},
		{"String", `{"alias":null}`},
	} {
		t.Run(tc.fieldType, func(t *testing.T) {
			s, err := exec.ParseSDL(`type Query { ping: String } type Subscription { event: ` + tc.fieldType + ` }`)
			if err != nil {
				t.Fatal(err)
			}
			source := make(chan *string, 2)
			source <- nil
			next := "next"
			source <- &next
			close(source)
			s.Subscription.Fields["event"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
				return source, nil
			}
			stream, err := exec.New(s, nil).Subscribe(t.Context(), core.Request{Query: `subscription { alias: event }`})
			if err != nil {
				t.Fatal(err)
			}
			first := <-stream
			data, err := json.Marshal(first.Data)
			if err != nil || string(data) != tc.wantData || first.DataNull != (tc.fieldType == "String!") {
				t.Errorf("first event = %#v, data = %s, error = %v", first, data, err)
			}
			if tc.fieldType == "String!" {
				if len(first.Errors) != 1 || len(first.Errors[0].Path) != 1 || first.Errors[0].Path[0] != "alias" ||
					len(first.Errors[0].Locations) != 1 || first.Errors[0].Locations[0] != (core.Location{Line: 1, Column: 16}) {
					t.Errorf("unexpected completion errors: %+v", first.Errors)
				}
			} else if len(first.Errors) != 0 {
				t.Errorf("unexpected nullable field errors: %+v", first.Errors)
			}
			raw, err := json.Marshal(<-stream)
			if err != nil || string(raw) != `{"data":{"alias":"next"}}` {
				t.Fatalf("next event = %s, error = %v", raw, err)
			}
		})
	}
}

func roadmapSubscriptionSchema(t *testing.T) *schema.Schema {
	t.Helper()
	s, err := exec.ParseSDL(`type Query { ping: String } type Subscription { event(limit: Int = 7): String }`)
	if err != nil {
		t.Fatal(err)
	}
	s.Subscription.Fields["event"].Resolver = func(context.Context, schema.ResolveParams) (any, error) {
		stream := make(chan string)
		close(stream)
		return stream, nil
	}
	return s
}

func TestRoadmapAuditSubscriptionCollectedRoot(t *testing.T) {
	for _, query := range []string{
		`subscription { ... on Subscription { event } }`,
		`subscription { ...Root } fragment Root on Subscription { event }`,
		`subscription { event event }`,
	} {
		t.Run(query, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if _, err := exec.New(roadmapSubscriptionSchema(t), nil).Subscribe(ctx, core.Request{Query: query}); err != nil {
				t.Fatalf("valid subscription with one collected root field rejected: %v", err)
			}
		})
	}
}

func TestSubscriptionRejectsInvalidCollectedRoots(t *testing.T) {
	for _, query := range []string{
		`subscription {}`,
		`subscription Named { first: event second: event }`,
		`subscription { __typename }`,
		`subscription { event @skip(if: false) }`,
		`subscription { ...Root @include(if: true) } fragment Root on Subscription { event }`,
		`subscription { ...Loop } fragment Loop on Subscription { ...Loop event }`,
		`subscription { ...Missing }`,
	} {
		t.Run(query, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if _, err := exec.New(roadmapSubscriptionSchema(t), nil).Subscribe(ctx, core.Request{Query: query}); err == nil {
				t.Fatal("invalid subscription accepted")
			}
		})
	}
}

func TestSubscriptionRepeatedRootFragmentIsCollectedOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	query := `subscription { ...Root ...Root } fragment Root on Subscription { event }`
	if _, err := exec.New(roadmapSubscriptionSchema(t), nil).Subscribe(ctx, core.Request{Query: query}); err != nil {
		t.Fatal(err)
	}
}
