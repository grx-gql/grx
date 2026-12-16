package exec

import (
	"context"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

func TestExecuteCanceledBeforePreparation(t *testing.T) {
	parses := 0
	s, err := schema.Build(schema.Config{
		Query: operationTokenOnlyQuery{}, Mutation: operationTokenOnlyQuery{},
		Scalars: []schema.ScalarConfig{{
			Type: operationToken(""), Name: "Token",
			Parse: func(raw any) (any, error) {
				parses++
				return operationToken(raw.(string)), nil
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	parent := core.WithRequestID(t.Context(), "test-id")
	canceled, cancel := context.WithCancel(parent)
	cancel()
	expired, stop := context.WithTimeout(parent, 0)
	defer stop()
	for _, tc := range []struct {
		ctx   context.Context
		query string
	}{
		{canceled, "query($v:Token!) { a:take(value:$v) b:take(value:$v) }"},
		{expired, "mutation($v:Token!) { take(value:$v) }"},
		{canceled, "{"},
	} {
		parses = 0
		hooks := &hookPlugin{}
		e := New(s, []plugins.Plugin{hooks})
		res := e.Execute(tc.ctx, core.Request{Query: tc.query, Variables: map[string]any{"v": "hello"}})
		if len(hooks.seen) != 0 || parses != 0 {
			t.Errorf("%q ran hooks %v and %d scalar parses", tc.query, hooks.seen, parses)
		}
		if res.Data != nil || res.DataNull || res.Extensions["requestId"] != "test-id" ||
			len(res.Errors) != 1 || res.Errors[0].Message != tc.ctx.Err().Error() ||
			res.Errors[0].Extensions["classification"] != "request" {
			t.Errorf("%q unexpected cancellation response %+v", tc.query, res)
		}
	}
}
