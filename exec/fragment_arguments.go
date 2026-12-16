package exec

import (
	"maps"
	"slices"
	"strings"

	"github.com/grx-gql/grx/schema"
)

// WithExperimentalFragmentArguments enables the GraphQL.js v17 fragment syntax.
func WithExperimentalFragmentArguments() ExecutorOption {
	return func(e *Executor) { e.fragmentArguments = true }
}

func validateFragmentParameters(s *schema.Schema, fd *fragmentDef) []validationError {
	params := fd.Parameters
	errs := validateVariableDefinitions(s, *params)
	used := make(map[string]bool, len(params.Variables))
	for _, use := range fd.VariableUses {
		used[use.Name] = true
	}
	for name, def := range params.VariableDefinitions {
		if !used[name] {
			errs = append(errs, newValidationError(def.Location, "Unused parameter $%s on fragment %s.", name, fd.Name))
		}
		if len(def.Directives) > 0 {
			errs = append(errs, validateDirectives(s, selection{Directives: def.Directives, Location: def.Location}, "VARIABLE_DEFINITION", variableScope{Types: params.VariableTypes, Definitions: params.VariableDefinitions})...)
		}
	}
	return errs
}

func validateSpreadArguments(s *schema.Schema, sel selection, fd *fragmentDef, scope variableScope) []validationError {
	var errs []validationError
	params := fd.Parameters
	for name, value := range sel.Arguments {
		if params == nil || params.VariableTypes[name] == "" {
			errs = append(errs, newValidationError(sel.Location, "Unknown argument %q on fragment %s.", name, fd.Name))
			continue
		}
		ref := params.VariableTypes[name]
		if !isInputType(s.Types[looseTypeName(ref)]) {
			continue
		}
		typ := variableTypeFromReference(s, ref)
		errs = append(errs, validateInputValue(typ, value, sel.Location, name)...)
		errs = append(errs, validateVariablePositions(typ, value, params.VariableDefinitions[name].DefaultValue, sel.Location, scope)...)
	}
	if params != nil {
		for name, def := range params.VariableDefinitions {
			if _, ok := sel.Arguments[name]; !ok && !def.HasDefault && strings.HasSuffix(params.VariableTypes[name], "!") {
				errs = append(errs, newValidationError(sel.Location, "Missing required argument %q on fragment %s.", name, fd.Name))
			}
		}
	}
	return errs
}

func usesOnlyParameters(fd *fragmentDef) bool {
	for _, use := range fd.VariableUses {
		if fd.Parameters.VariableTypes[use.Name] == "" {
			return false
		}
	}
	return true
}

// Each fragment sees only its own parameters and operation variables.
func fragmentVariables(fd *fragmentDef, globals *variableScope) variableScope {
	scope := variableScope{globals: globals, Types: globals.Types, Definitions: globals.Definitions}
	if params := fd.Parameters; params != nil {
		if len(globals.Types) == 0 || usesOnlyParameters(fd) {
			scope.Types, scope.Definitions = params.VariableTypes, params.VariableDefinitions
			return scope
		}
		scope.Types = make(map[string]string, len(globals.Types)+len(params.Variables))
		scope.Definitions = make(map[string]variableDefinition, len(globals.Definitions)+len(params.Variables))
		maps.Copy(scope.Types, globals.Types)
		maps.Copy(scope.Types, params.VariableTypes)
		maps.Copy(scope.Definitions, globals.Definitions)
		maps.Copy(scope.Definitions, params.VariableDefinitions)
	}
	return scope
}

// Keep operation references symbolic across spreads. Bind each consuming
// field independently so mutable values never cross resolver boundaries.
type fragmentInputs struct {
	globals map[string]any
	params  *document
	values  map[string]any
}

func (f fragmentInputs) parameter(name string) (any, bool) {
	if value, present := f.values[name]; present {
		return value, true
	}
	def := f.params.VariableDefinitions[name]
	return def.DefaultValue, def.HasDefault
}

func (f fragmentInputs) substitute(input any) (any, bool) {
	ref, ok := input.(variableRef)
	if !ok {
		return transformFragmentContainer(input, f.substitute)
	}
	if f.params != nil && f.params.VariableTypes[ref.Name] != "" {
		return f.parameter(ref.Name)
	}
	if f.globals != nil {
		if value, present := f.globals[ref.Name]; value == nil {
			return nil, present
		}
	}
	return input, true
}

func (f fragmentInputs) bind(input any) (any, bool) {
	ref, ok := input.(variableRef)
	if !ok {
		return transformFragmentContainer(input, f.bind)
	}
	if f.params != nil && f.params.VariableTypes[ref.Name] != "" {
		var present bool
		input, present = f.parameter(ref.Name)
		if !present {
			return nil, false
		}
	}
	return bindVariableValue(input, operationVariableValues{provided: f.globals})
}

func transformFragmentContainer(input any, transform inputValueTransform) (any, bool) {
	switch v := input.(type) {
	case []any:
		items := make([]any, len(v))
		for i, item := range v {
			items[i], _ = transform(item)
		}
		return items, true
	case map[string]any:
		return transformInputValueMap(v, transform), true
	}
	return input, true
}

func expandFragments(op document, globals map[string]any) (document, error) {
	scope := fragmentInputs{globals: globals}
	selections, err := scope.expand(op.Selections, op.Fragments)
	if err != nil {
		return document{}, err
	}
	op.Selections = selections
	if globals != nil {
		op.Directives = transformDirectiveValues(op.Directives, scope.bind)
	}
	op.Fragments = nil
	return op, nil
}

// Expand only validated, acyclic spreads. Never mutate cached definitions.
func (f fragmentInputs) expand(sels []selection, fragments map[string]*fragmentDef) ([]selection, error) {
	if len(sels) == 0 {
		return nil, nil
	}
	out := make([]selection, len(sels))
	resolve := f.substitute
	if f.globals != nil {
		resolve = f.bind
	}
	for i, sel := range sels {
		if f.globals != nil && len(sel.Directives) != 0 {
			sel.Directives = transformDirectiveValues(sel.Directives, resolve)
			if skip, include, err := evalSkipInclude(sel.Directives); err == nil && (skip || !include) {
				out[i] = excludedSelection(sel, fragments)
				continue
			}
		}
		child := f
		if sel.isFragmentSpread() {
			sel.Arguments = transformInputValueMap(sel.Arguments, f.substitute)
			fd := fragments[sel.FragmentSpread]
			child = fragmentInputs{globals: f.globals, params: fd.Parameters, values: sel.Arguments}
			if fd.Parameters != nil {
				for name, typ := range fd.Parameters.VariableTypes {
					if !strings.HasSuffix(typ, "!") {
						continue
					}
					raw, ok := sel.Arguments[name]
					if !ok && fd.Parameters.VariableDefinitions[name].HasDefault {
						continue
					}
					if raw == nil {
						return nil, newValidationError(sel.Location, "Fragment %s expects non-null argument %s.", fd.Name, name)
					}
				}
			}
			sel = inlineSpread(sel, fd)
		} else {
			sel.Arguments = transformInputValueMap(sel.Arguments, resolve)
		}
		var err error
		sel.Selections, err = child.expand(sel.Selections, fragments)
		if err != nil {
			return nil, err
		}
		out[i] = sel
	}
	return out, nil
}

func inlineSpread(sel selection, fd *fragmentDef) selection {
	sel.InlineFragmentOn = fd.TypeCondition
	sel.FragmentSpread = ""
	sel.Arguments = nil
	sel.Selections = fd.Selections
	return sel
}

// Preserve the expanded shape for document limits without binding arguments
// or evaluating directives inside a branch that cannot run.
func excludedSelection(sel selection, fragments map[string]*fragmentDef) selection {
	if sel.isFragmentSpread() {
		sel = inlineSpread(sel, fragments[sel.FragmentSpread])
	}
	var children []selection
	for i, child := range sel.Selections {
		if !child.isFragmentSpread() && len(child.Selections) == 0 {
			continue
		}
		if children == nil {
			children = slices.Clone(sel.Selections)
		}
		children[i] = excludedSelection(child, fragments)
	}
	if children != nil {
		sel.Selections = children
	}
	return sel
}

func validateExpandedMerges(s *schema.Schema, parent schema.Type, sels []selection) []validationError {
	errs := validateFieldMergeConflicts(s, parent, sels, nil)
	for i := range sels {
		sel := &sels[i]
		if len(sel.Selections) == 0 {
			continue
		}
		child := parent
		if sel.isField() {
			child = innerNamedType(mergeFieldType(mergeField{Parent: parent, Selection: sel}))
		} else if sel.InlineFragmentOn != "" {
			child = s.Types[sel.InlineFragmentOn]
		}
		errs = append(errs, validateExpandedMerges(s, child, sel.Selections)...)
	}
	return errs
}
