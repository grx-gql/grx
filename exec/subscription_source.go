package exec

import (
	"context"

	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

func (e *Executor) resolveSubscriptionSource(ctx context.Context, root *schema.Object, field *schema.Field, selected selection) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var path []string
	if e.fieldAuthorizer != nil || len(e.fieldStarters) > 0 {
		path = []string{selected.responseKey()}
	}
	if e.fieldAuthorizer != nil {
		if err := e.fieldAuthorizer(ctx, FieldAuthorizationContext{
			ParentType: root.Name(), FieldName: selected.Name, Path: path,
		}); err != nil {
			e.notifyError(ctx, err)
			return nil, e.maskError(err, false)
		}
	}
	var fieldCtx plugins.FieldContext
	if len(e.fieldStarters) > 0 {
		fieldCtx = e.fieldContext(root, field, selected.Name, path)
	}
	for _, hook := range e.fieldStarters {
		if err := hook.FieldResolveStart(ctx, fieldCtx); err != nil {
			e.notifyError(ctx, err)
			return nil, e.maskError(err, true)
		}
	}
	args, err := coerceArguments(field.Args, selected.Arguments)
	if err != nil {
		e.notifyError(ctx, err)
		return nil, e.maskError(err, false)
	}
	var source any
	if err = ctx.Err(); err == nil {
		source, err = e.invokeResolver(ctx, nil, field, nil, args)
		if err != nil && len(e.fieldErrorHandlers) != 0 {
			if path == nil {
				path = []string{selected.responseKey()}
			}
			e.notifyFieldError(ctx, path, err)
		}
	}
	for _, ender := range e.fieldEnders {
		ender.FieldResolveEnd(ctx, fieldCtx, err)
	}
	if err != nil {
		e.notifyError(ctx, err)
		if err == ctx.Err() {
			return nil, err
		}
		return nil, e.maskError(err, true)
	}
	return source, nil
}
