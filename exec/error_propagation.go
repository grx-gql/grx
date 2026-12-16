package exec

import (
	"context"
	"maps"

	"github.com/grx-gql/grx/schema"
)

const disablePropagationDirective = "experimental_disableErrorPropagation"

// WithExperimentalDisableErrorPropagation enables an operation directive that
// keeps successful siblings when an error would otherwise null their parent.
func WithExperimentalDisableErrorPropagation() ExecutorOption {
	return func(e *Executor) {
		if e.Schema == nil {
			return
		}
		view := *e.Schema
		view.DirectiveDefinitions = make(map[string]*schema.DirectiveDefinition, len(e.Schema.DirectiveDefinitions)+1)
		maps.Copy(view.DirectiveDefinitions, e.Schema.DirectiveDefinitions)
		view.DirectiveDefinitions[disablePropagationDirective] = &schema.DirectiveDefinition{
			Name: disablePropagationDirective, Description: "Disables error propagation.", Locations: []string{"QUERY", "MUTATION", "SUBSCRIPTION"},
		}
		e.Schema = &view
		e.allowPartialData = true
	}
}

type propagationKey struct{ executor *Executor }

func (e *Executor) propagationContext(ctx context.Context, doc document) context.Context {
	if !e.allowPartialData {
		return ctx
	}
	for _, d := range doc.Directives {
		if d.Name == disablePropagationDirective {
			return context.WithValue(ctx, propagationKey{e}, true)
		}
	}
	// A resolver can execute another operation using the parent context.
	if e.partialData(ctx) {
		return context.WithValue(ctx, propagationKey{e}, false)
	}
	return ctx
}

func (e *Executor) partialData(ctx context.Context) bool {
	return e.allowPartialData && ctx.Value(propagationKey{e}) == true
}

func (e *Executor) propagates(ctx context.Context, t schema.Type) bool {
	return !isNullableGraphQLType(t) && !e.partialData(ctx)
}
