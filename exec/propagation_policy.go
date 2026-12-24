package exec

import (
	"context"

	"github.com/grx-gql/grx/schema"
)

type propagationKey struct{ executor *Executor }

func (e *Executor) partialData(ctx context.Context) bool {
	return e.allowPartialData && ctx.Value(propagationKey{e}) == true
}

// propagates decides whether a null result invalidates the enclosing value.
func (e *Executor) propagates(ctx context.Context, t schema.Type) bool {
	return !isNullableGraphQLType(t) && !e.partialData(ctx)
}
