package exec

import (
	"context"
	"fmt"
	"time"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

// Keep formatted wrapper names local to the executor. Fields may be shared
// by several executors and the caller owns the schema.
func buildFieldReturnTypeNames(s *schema.Schema) map[*schema.Field]string {
	if s == nil {
		return nil
	}
	names := make(map[*schema.Field]string)
	for _, typ := range s.Types {
		object, ok := typ.(*schema.Object)
		if !ok {
			continue
		}
		for _, field := range object.Fields {
			switch field.Type.(type) {
			case *schema.List, *schema.NonNull:
				names[field] = field.Type.Name()
			}
		}
	}
	return names
}

func (e *Executor) fieldContext(object *schema.Object, field *schema.Field, name string, path []string) plugins.FieldContext {
	// Named types already store their name. A manually assembled schema may
	// also contain objects outside the schema type registry.
	returnType, cached := e.fieldReturnTypeNames[field]
	if !cached {
		returnType = field.Type.Name()
	}
	return plugins.FieldContext{Path: path, FieldName: name, ParentType: object.Name(), ReturnType: returnType}
}

func (e *Executor) notifyFieldError(ctx context.Context, path []string, err error) {
	for _, handler := range e.fieldErrorHandlers {
		handler.FieldResolveError(ctx, path, err)
	}
}

type resolvedField struct {
	key           string
	field         *schema.Field
	value         any
	errors        []core.Error
	wire          bool
	path          []any
	fieldContext  plugins.FieldContext
	start         time.Time
	resolverError error
}

func (e *Executor) prepareSelectedField(ctx context.Context, object *schema.Object, source any, selected selection, path []any, arena *pathArena) resolvedField {
	if err := ctx.Err(); err != nil {
		return resolvedField{errors: []core.Error{newFieldError(err.Error(), path, core.Location{})}}
	}

	key := selected.responseKey()
	if selected.Name == "__typename" {
		return resolvedField{key: key, value: object.Name(), wire: true}
	}

	field, ok := object.Fields[selected.Name]
	if !ok {
		return resolvedField{key: key, errors: []core.Error{newFieldError(
			fmt.Sprintf(`Cannot query field "%s" on type "%s".`, selected.Name, object.Name()),
			extendAppendedPath(arena, path, key), selected.Location)}}
	}

	fieldPath := extendAppendedPath(arena, path, key)

	needFieldContext := len(e.fieldStarters) > 0 || e.apolloTracing
	var pathParts []string
	if e.fieldAuthorizer != nil || needFieldContext {
		pathParts = pathStrings(fieldPath)
	}

	if e.fieldAuthorizer != nil {
		err := e.fieldAuthorizer(ctx, FieldAuthorizationContext{
			ParentType: object.Name(),
			FieldName:  selected.Name,
			Path:       pathParts,
		})
		if err != nil {
			e.notifyError(ctx, err)
			return resolvedField{key: key, errors: []core.Error{newFieldError(e.maskError(err, false).Error(), fieldPath, selected.Location)}, wire: true}
		}
	}

	fieldCtx := plugins.FieldContext{Path: pathParts}
	if needFieldContext {
		fieldCtx = e.fieldContext(object, field, selected.Name, pathParts)
	}
	for _, hook := range e.fieldStarters {
		if err := hook.FieldResolveStart(ctx, fieldCtx); err != nil {
			e.notifyError(ctx, err)
			return resolvedField{key: key, errors: []core.Error{newFieldError(e.maskError(err, true).Error(), fieldPath, selected.Location)}, wire: true}
		}
	}

	var fieldStart time.Time
	if e.apolloTracing {
		fieldStart = time.Now()
	}

	args, err := coerceArguments(field.Args, selected.Arguments)
	if err != nil {
		e.notifyError(ctx, err)
		return resolvedField{key: key, errors: []core.Error{newFieldError(e.maskError(err, false).Error(), fieldPath, selected.Location)}, wire: true}
	}

	value, resolverErr := e.invokeResolver(ctx, arena, field, source, args)
	var resolverMsgs []core.Error
	if resolverErr != nil {
		e.notifyError(ctx, resolverErr)
		resolverMsgs = []core.Error{newFieldError(e.maskError(resolverErr, true).Error(), fieldPath, selected.Location)}
		value = nil
	}

	return resolvedField{key: key, field: field, value: value, errors: resolverMsgs, wire: true, path: fieldPath, fieldContext: fieldCtx, start: fieldStart, resolverError: resolverErr}
}

func (e *Executor) completeResolvedField(ctx context.Context, selected selection, fragments map[string]*fragmentDef, arena *pathArena, result *resolvedField) (string, any, []core.Error, bool) {
	if result.field == nil {
		return result.key, result.value, result.errors, result.wire
	}
	field, value, fieldPath := result.field, result.value, result.path
	resolverErr, resolverMsgs := result.resolverError, result.errors
	var resolved any
	var nestedErrors []core.Error
	streamed := false
	if collector := arenaCollector(arena); collector != nil && resolverErr == nil && value != nil {
		if active, initialCount, label := streamDirective(selected.Directives); active {
			if itemType, ok := listItemType(field.Type); ok && !isNilPointer(value) {
				resolved, nestedErrors = e.completeListStreamed(ctx, itemType, value, selected.Selections, fragments, fieldPath, initialCount, label, collector)
				streamed = true
			}
		}
	}
	if !streamed && resolverErr == nil {
		resolved, nestedErrors = e.completeValue(ctx, field.Type, value, selected.Selections, fragments, fieldPath)
	}
	errs := append(resolverMsgs, completionErrorLocations(nestedErrors, selected.Location)...)

	e.endResolvedField(ctx, arena, result)

	return result.key, resolved, errs, true
}

func (e *Executor) endResolvedField(ctx context.Context, arena *pathArena, result *resolvedField) {
	if result.field == nil {
		return
	}
	// Loaders may finish with an error after the resolver has returned.
	if result.resolverError != nil && len(e.fieldErrorHandlers) != 0 {
		path := result.fieldContext.Path
		if path == nil {
			path = pathStrings(result.path)
		}
		e.notifyFieldError(ctx, path, result.resolverError)
	}
	for _, ender := range e.fieldEnders {
		ender.FieldResolveEnd(ctx, result.fieldContext, result.resolverError)
	}
	if e.apolloTracing {
		recordApolloFieldTrace(arena, result.fieldContext, result.start, time.Now())
	}
}
