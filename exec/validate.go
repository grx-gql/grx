package exec

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

// ValidateDocument validates every operation in the executable document.
// The selected operation is retained in the signature for executor compatibility.
func ValidateDocument(s *schema.Schema, bundle documentBundle, _ document) []validationError {
	return validationOptions{}.validateDocument(s, bundle)
}

type validationOptions struct {
	hideSuggestions bool
}

func (opts validationOptions) validateDocument(s *schema.Schema, bundle documentBundle) []validationError {
	if s == nil {
		return nil
	}
	var errs []validationError
	errs = append(errs, validateUniqueOperationNames(bundle)...)
	errs = append(errs, validateLoneAnonymousOperation(bundle)...)
	errs = append(errs, validateFragmentDefinitions(s, bundle)...)
	usedFragments := make(map[string]bool)
	for _, op := range bundle.operations {
		reachable := usedFragments
		if len(bundle.operations) > 1 {
			reachable = make(map[string]bool)
		}
		collectReachableFragments(op.Selections, bundle.fragments, reachable)
		if len(bundle.operations) > 1 {
			for name := range reachable {
				usedFragments[name] = true
			}
		}
		errs = append(errs, validateDefinitionDirectives(s, bundle, op, reachable)...)
		if len(op.Variables) > 0 || bundle.hasVariableRefs {
			errs = append(errs, validateVariables(op, bundle.fragments, reachable)...)
		}
		errs = append(errs, validateVariableDefinitions(s, op)...)
		errs = append(errs, validateDeferStreamLabels(op)...)
		root, rootErr := rootObjectForKind(s, op.Kind)
		if rootErr != nil {
			errs = append(errs, newValidationError(op.Location, "%s", rootErr.Error()))
			continue
		}
		if op.Kind == operationSubscription {
			errs = append(errs, validateSubscriptionRoot(op, root)...)
		}
		errs = append(errs, opts.validateSelections(s, root, op.Selections, bundle.fragments, usedFragments, nil, root.Name(), variableScope{Types: op.VariableTypes, Definitions: op.VariableDefinitions})...)
	}
	for name, fragment := range bundle.fragments {
		if !usedFragments[name] {
			errs = append(errs, newValidationError(locationForOffset(bundle.source, fragment.NameOffset), `Fragment "%s" is never used.`, name))
		}
	}
	return errs
}

func validateUniqueOperationNames(bundle documentBundle) []validationError {
	if len(bundle.operations) < 2 {
		return nil
	}
	seen := make(map[string]core.Location)
	var errs []validationError
	for _, op := range bundle.operations {
		if op.Name == "" {
			continue
		}
		if prev, dup := seen[op.Name]; dup {
			errs = append(errs,
				newValidationError(prev, `There can be only one operation named "%s".`, op.Name),
				newValidationError(op.Location, `There can be only one operation named "%s".`, op.Name),
			)
		} else {
			seen[op.Name] = op.Location
		}
	}
	return errs
}

func validateLoneAnonymousOperation(bundle documentBundle) []validationError {
	if len(bundle.operations) <= 1 {
		return nil
	}
	var errs []validationError
	for _, op := range bundle.operations {
		if op.Name == "" {
			errs = append(errs, newValidationError(op.Location,
				"This anonymous operation must be the only defined operation."))
		}
	}
	return errs
}

func validateFragmentDefinitions(s *schema.Schema, bundle documentBundle) []validationError {
	var errs []validationError
	for _, fd := range bundle.fragments {
		typeValue, ok := s.Types[fd.TypeCondition]
		if !ok {
			errs = append(errs, newValidationError(locationForOffset(bundle.source, fd.NameOffset),
				`Unknown type "%s".`, fd.TypeCondition))
			continue
		}
		if !isCompositeType(typeValue) {
			errs = append(errs, newValidationError(locationForOffset(bundle.source, fd.NameOffset),
				`Fragment "%s" cannot condition on non composite type "%s".`, fd.Name, fd.TypeCondition))
		}
	}
	return errs
}

func (opts validationOptions) validateSelections(
	s *schema.Schema,
	parent schema.Type,
	selections []selection,
	fragments map[string]*fragmentDef,
	usedFragments map[string]bool,
	spreadStack []string,
	parentTypeName string,
	variables variableScope,
) []validationError {
	var errs []validationError
	errs = append(errs, validateFieldMergeConflicts(s, parent, selections, fragments)...)

	for _, sel := range selections {
		switch {
		case sel.isFragmentSpread():
			errs = append(errs, opts.validateFragmentSpread(s, parent, sel, fragments, usedFragments, spreadStack, parentTypeName, variables)...)
		case sel.isInlineFragment():
			errs = append(errs, opts.validateInlineFragment(s, parent, sel, fragments, usedFragments, spreadStack, variables)...)
		case sel.isField():
			errs = append(errs, opts.validateField(s, parent, sel, fragments, usedFragments, spreadStack, variables)...)
		default:
			errs = append(errs, newValidationError(sel.Location, "Invalid selection."))
		}
	}

	return errs
}

func (opts validationOptions) validateFragmentSpread(
	s *schema.Schema,
	parent schema.Type,
	sel selection,
	fragments map[string]*fragmentDef,
	usedFragments map[string]bool,
	spreadStack []string,
	parentTypeName string,
	variables variableScope,
) []validationError {
	name := sel.FragmentSpread
	fd, ok := fragments[name]
	if !ok {
		return []validationError{newValidationError(sel.Location, `Unknown fragment "%s".`, name)}
	}
	usedFragments[name] = true

	for _, active := range spreadStack {
		if active == name {
			return []validationError{newValidationError(sel.Location,
				`Cannot spread fragment "%s" within itself.`, name)}
		}
	}

	var errs []validationError
	errs = append(errs, validateDirectives(s, sel, "FRAGMENT_SPREAD", variables)...)

	condType, ok := s.Types[fd.TypeCondition]
	if !ok || !isCompositeType(condType) {
		return errs
	}
	if parent != nil && !compositeTypesOverlap(parent, condType) {
		return append(errs, newValidationError(sel.Location, `Fragment cannot be spread here as objects of type "%s" can never be of type "%s".`, parentTypeName, fd.TypeCondition))
	}

	nextStack := append(append([]string{}, spreadStack...), name)
	errs = append(errs, opts.validateSelections(s, condType, fd.Selections, fragments, usedFragments, nextStack, fd.TypeCondition, variables)...)
	return errs
}

func (opts validationOptions) validateInlineFragment(
	s *schema.Schema,
	parent schema.Type,
	sel selection,
	fragments map[string]*fragmentDef,
	usedFragments map[string]bool,
	spreadStack []string,
	variables variableScope,
) []validationError {
	var errs []validationError
	errs = append(errs, validateDirectives(s, sel, "INLINE_FRAGMENT", variables)...)

	cond := sel.InlineFragmentOn
	if cond == "" {
		if parent == nil {
			return errs
		}
		return append(errs, opts.validateSelections(s, parent, sel.Selections, fragments, usedFragments, spreadStack, parent.Name(), variables)...)
	}

	typeValue, ok := s.Types[cond]
	if !ok {
		return append(errs, newValidationError(sel.Location, `Unknown type "%s".`, cond))
	}
	if !isCompositeType(typeValue) {
		return append(errs, newValidationError(sel.Location,
			`Fragment cannot condition on non composite type "%s".`, cond))
	}
	if parent != nil && !compositeTypesOverlap(parent, typeValue) {
		return append(errs, newValidationError(sel.Location,
			`Fragment cannot be spread here as objects of type "%s" can never be of type "%s".`,
			parent.Name(), cond))
	}

	return append(errs, opts.validateSelections(s, typeValue, sel.Selections, fragments, usedFragments, spreadStack, cond, variables)...)
}

func (opts validationOptions) validateField(
	s *schema.Schema,
	parent schema.Type,
	sel selection,
	fragments map[string]*fragmentDef,
	usedFragments map[string]bool,
	spreadStack []string,
	variables variableScope,
) []validationError {
	if parent == nil {
		return []validationError{newValidationError(sel.Location, "Cannot select field on abstract parent without type condition.")}
	}

	var errs []validationError
	if len(sel.Directives) > 0 {
		errs = append(errs, validateDirectives(s, sel, "FIELD", variables)...)
	}

	fieldName := sel.Name
	if fieldName == "__typename" {
		errs = append(errs, validateArguments(sel, &schema.Field{}, parent.Name(), variables)...)
		if len(sel.Selections) > 0 {
			errs = append(errs, newValidationError(sel.Location,
				`Field "%s" must not have a selection since type "String" has no subfields.`, sel.responseKey()))
		}
		return errs
	}

	field, ok := selectionField(parent, fieldName)
	if !ok {
		return append(errs, newValidationError(sel.Location,
			`Cannot query field "%s" on type "%s".`, fieldName, parent.Name()))
	}

	if len(sel.Arguments) > 0 || len(field.Args) > 0 {
		errs = append(errs, validateArguments(sel, field, parent.Name(), variables)...)
	}

	fieldType := field.Type
	if isLeafType(fieldType) {
		if len(sel.Selections) > 0 {
			errs = append(errs, newValidationError(sel.Location,
				`Field "%s" must not have a selection since type "%s" has no subfields.`,
				sel.responseKey(), typeString(fieldType)))
		}
		return errs
	}

	if len(sel.Selections) == 0 {
		name := sel.responseKey()
		typ := typeString(fieldType)
		var message string
		if opts.hideSuggestions {
			message = `Field "` + name + `" of type "` + typ + `" must have a selection of subfields.`
		} else {
			message = `Field "` + name + `" of type "` + typ + `" must have a selection of subfields. Did you mean "` + name + ` { ... }"?`
		}
		return append(errs, validationError{message: message, locations: []core.Location{sel.Location}})
	}

	childParent := innerNamedType(fieldType)
	errs = append(errs, opts.validateSelections(s, childParent, sel.Selections, fragments, usedFragments, spreadStack, typeString(fieldType), variables)...)
	return errs
}

func validateArguments(sel selection, field *schema.Field, parentType string, variables variableScope) []validationError {
	var errs []validationError
	seenArgs := make(map[string]bool)

	for argName := range sel.Arguments {
		if seenArgs[argName] {
			errs = append(errs, newValidationError(sel.Location,
				`There can be only one argument named "%s".`, argName))
			continue
		}
		seenArgs[argName] = true

		arg, found := fieldArg(field, argName)
		if !found {
			errs = append(errs, newValidationError(sel.Location,
				`Unknown argument "%s" on field "%s" of type "%s".`, argName, sel.Name, parentType))
			continue
		}
		errs = append(errs, validateVariablePositions(arg.Type, sel.Arguments[argName], arg.DefaultValue, sel.Location, variables)...)
		errs = append(errs, validateInputValue(arg.Type, sel.Arguments[argName], sel.Location)...)
	}

	for _, arg := range field.Args {
		if _, ok := sel.Arguments[arg.Name]; ok {
			continue
		}
		if arg.DefaultValue != nil {
			continue
		}
		if _, isRequired := arg.Type.(*schema.NonNull); isRequired {
			errs = append(errs, newValidationError(sel.Location,
				`Field "%s" argument "%s" of type "%s" is required, but it was not provided.`,
				sel.Name, arg.Name, typeString(arg.Type)))
		}
	}

	return errs
}

func validateVariables(op document, fragments map[string]*fragmentDef, reachable map[string]bool) []validationError {
	declared := make(map[string]bool, len(op.Variables))
	for _, name := range op.Variables {
		declared[name] = false
	}
	var errs []validationError
	checkUses := func(uses []variableUse) {
		for _, variable := range uses {
			if _, ok := declared[variable.Name]; !ok {
				errs = append(errs, newValidationError(variable.Location, `Variable "$%s" is not defined by operation "%s".`, variable.Name, op.Name))
			} else {
				declared[variable.Name] = true
			}
		}
	}
	checkUses(op.VariableUses)
	for name := range reachable {
		checkUses(fragments[name].VariableUses)
	}
	for name, used := range declared {
		if !used {
			errs = append(errs, newValidationError(op.VariableDefinitions[name].Location, `Variable "$%s" is never used in operation "%s".`, name, op.Name))
		}
	}
	return errs
}

func fieldArg(field *schema.Field, name string) (schema.InputValue, bool) {
	if field == nil {
		return schema.InputValue{}, false
	}
	if field.ArgsByName != nil {
		arg, ok := field.ArgsByName[name]
		return arg, ok
	}
	for _, arg := range field.Args {
		if arg.Name == name {
			return arg, true
		}
	}
	return schema.InputValue{}, false
}

// executableDirectiveLocations maps built-in directives that are valid on
// executable documents to the location(s) where they may appear.
var executableDirectiveLocations = map[string]map[string]bool{
	"skip":    {"FIELD": true, "FRAGMENT_SPREAD": true, "INLINE_FRAGMENT": true},
	"include": {"FIELD": true, "FRAGMENT_SPREAD": true, "INLINE_FRAGMENT": true},
	"defer":   {"FIELD": true, "FRAGMENT_SPREAD": true, "INLINE_FRAGMENT": true},
	"stream":  {"FIELD": true},
}

func validateDirectives(s *schema.Schema, sel selection, location string, variables variableScope) []validationError {
	var errs []validationError
	seen := make(map[string]bool)
	for _, d := range sel.Directives {
		allowedLocs, known := executableDirectiveLocations[d.Name]
		definition := s.DirectiveDefinitions[d.Name]
		if !known && definition == nil {
			errs = append(errs, newValidationError(sel.Location, `Unknown directive "@%s".`, d.Name))
			continue
		}

		isRepeatable := definition != nil && definition.IsRepeatable
		if seen[d.Name] && !isRepeatable {
			errs = append(errs, newValidationError(sel.Location,
				`Directive "@%s" may not be used more than once at this location.`, d.Name))
			continue
		}
		seen[d.Name] = true

		allowed := allowedLocs[location]
		if definition != nil {
			allowed = slices.Contains(definition.Locations, location)
		}
		if !allowed {
			errs = append(errs, newValidationError(sel.Location,
				`Directive "@%s" may not be used on %s.`, d.Name, location))
		}
		if definition != nil {
			errs = append(errs, validateDefinedDirectiveArguments(sel.Location, d, definition, variables)...)
		} else {
			errs = append(errs, validateDirectiveArguments(sel.Location, d)...)
			for name, value := range d.Args {
				if inputType := builtinDirectiveArgumentTypes[d.Name][name]; inputType != nil {
					errs = append(errs, validateVariablePositions(inputType, value, nil, sel.Location, variables)...)
				}
			}
		}
	}
	return errs
}

var builtinDirectiveArgumentTypes = map[string]map[string]schema.Type{
	"skip":    {"if": &schema.NonNull{OfType: &schema.Scalar{TypeName: "Boolean"}}},
	"include": {"if": &schema.NonNull{OfType: &schema.Scalar{TypeName: "Boolean"}}},
	"defer":   {"if": &schema.Scalar{TypeName: "Boolean"}, "label": &schema.Scalar{TypeName: "String"}},
	"stream":  {"if": &schema.Scalar{TypeName: "Boolean"}, "label": &schema.Scalar{TypeName: "String"}, "initialCount": &schema.Scalar{TypeName: "Int"}},
}

func validateDirectiveArguments(loc core.Location, d directive) []validationError {
	for name := range d.Args {
		if builtinDirectiveArgumentTypes[d.Name][name] == nil {
			return []validationError{newValidationError(loc, `Unknown argument "%s" on directive "@%s".`, name, d.Name)}
		}
	}
	switch d.Name {
	case "skip", "include":
		raw, ok := d.Args["if"]
		if !ok {
			return []validationError{newValidationError(loc, `Directive "@%s" argument "if" of type "Boolean!" is required, but it was not provided.`, d.Name)}
		}
		if _, ok := raw.(variableRef); ok {
			return nil
		}
		if _, ok := raw.(bool); !ok {
			return []validationError{newValidationError(loc, `Argument "if" on directive "@%s" must be Boolean.`, d.Name)}
		}
	case "defer":
		if raw, ok := directiveArgumentValue(d.Args, "if"); ok {
			if _, ok := raw.(bool); !ok {
				return []validationError{newValidationError(loc, `Argument "if" on directive "@defer" must be Boolean.`)}
			}
		}
		if raw, ok := directiveArgumentValue(d.Args, "label"); ok {
			if _, ok := raw.(string); !ok {
				return []validationError{newValidationError(loc, `Argument "label" on directive "@defer" must be String.`)}
			}
		}
	case "stream":
		if raw, ok := directiveArgumentValue(d.Args, "if"); ok {
			if _, ok := raw.(bool); !ok {
				return []validationError{newValidationError(loc, `Argument "if" on directive "@stream" must be Boolean.`)}
			}
		}
		if raw, ok := directiveArgumentValue(d.Args, "label"); ok {
			if _, ok := raw.(string); !ok {
				return []validationError{newValidationError(loc, `Argument "label" on directive "@stream" must be String.`)}
			}
		}
		if raw, ok := directiveArgumentValue(d.Args, "initialCount"); ok {
			if n, ok := raw.(int); !ok || !inGraphQLIntRange(int64(n)) {
				return []validationError{newValidationError(loc, `Argument "initialCount" on directive "@stream" must be Int.`)}
			}
		}
	}
	return nil
}

// validateVariableDefinitions enforces variable name uniqueness, that every
// declared variable type names a known type, and that the type is an input
// type (scalar, enum, or input object) per the GraphQL spec.
func validateVariableDefinitions(s *schema.Schema, op document) []validationError {
	if len(op.Variables) == 0 {
		return nil
	}
	var errs []validationError
	// The parser records every declaration in order and one definition per name.
	if len(op.Variables) > len(op.VariableDefinitions) {
		seen := make(map[string]int, len(op.VariableDefinitions))
		for _, name := range op.Variables {
			seen[name]++
			if seen[name] == 2 {
				errs = append(errs, newValidationError(op.VariableDefinitions[name].Location,
					`There can be only one variable named "$%s".`, name))
			}
		}
	}
	for _, name := range op.Variables {
		typeRef := op.VariableTypes[name]
		base := looseTypeName(typeRef)
		if base == "" {
			continue
		}
		t, ok := s.Types[base]
		if !ok {
			errs = append(errs, newValidationError(op.VariableDefinitions[name].Location, `Unknown type "%s".`, base))
			continue
		}
		if !isInputType(t) {
			errs = append(errs, newValidationError(op.VariableDefinitions[name].Location,
				`Variable "$%s" cannot be non-input type "%s".`, name, typeRef))
			continue
		}
		if definition := op.VariableDefinitions[name]; definition.HasDefault {
			errs = append(errs, validateInputValue(variableTypeFromReference(s, typeRef), definition.DefaultValue, definition.Location)...)
		}
	}
	return errs
}

// validateDeferStreamLabels enforces that @defer/@stream labels are unique
// across the document and that the directives are not applied to root fields of
// mutation or subscription operations.
func validateDeferStreamLabels(op document) []validationError {
	var errs []validationError

	if op.Kind == operationMutation || op.Kind == operationSubscription {
		for _, sel := range op.Selections {
			if deferActive, _ := deferDirective(sel.Directives); deferActive {
				errs = append(errs, newValidationError(sel.Location,
					`@defer may not be used on root fields of a %s operation.`, op.Kind))
			}
			if streamActive, _, _ := streamDirective(sel.Directives); streamActive {
				errs = append(errs, newValidationError(sel.Location,
					`@stream may not be used on root fields of a %s operation.`, op.Kind))
			}
		}
	}

	// labels is allocated lazily so documents without @defer/@stream labels
	// (the common case) add no allocations on the validation hot path.
	var labels map[string]bool
	errs = walkDeferStreamLabels(op.Selections, &labels, errs)
	for _, fd := range op.Fragments {
		if fd != nil {
			errs = walkDeferStreamLabels(fd.Selections, &labels, errs)
		}
	}
	return errs
}

func walkDeferStreamLabels(sels []selection, labels *map[string]bool, errs []validationError) []validationError {
	for _, sel := range sels {
		for _, label := range deferStreamLabels(sel.Directives) {
			if *labels == nil {
				*labels = make(map[string]bool)
			}
			if (*labels)[label] {
				errs = append(errs, newValidationError(sel.Location,
					`Defer/Stream directive label "%s" must be unique.`, label))
			} else {
				(*labels)[label] = true
			}
		}
		errs = walkDeferStreamLabels(sel.Selections, labels, errs)
	}
	return errs
}

func deferStreamLabels(dirs []directive) []string {
	var out []string
	if active, label := deferDirective(dirs); active && label != "" {
		out = append(out, label)
	}
	if active, _, label := streamDirective(dirs); active && label != "" {
		out = append(out, label)
	}
	return out
}

// validateInputValue checks a literal (non-variable) argument or input value
// against its expected schema type, covering null-in-non-null, scalar/enum
// representation, list shape, and input-object field rules.
func validateInputValue(t schema.Type, value any, loc core.Location) []validationError {
	if _, ok := value.(variableRef); ok {
		return nil // variable position compatibility is checked separately
	}
	switch typed := t.(type) {
	case *schema.NonNull:
		if value == nil {
			return []validationError{newValidationError(loc,
				`Expected value of type "%s", found null.`, typed.Name())}
		}
		return validateInputValue(typed.OfType, value, loc)
	case *schema.List:
		if value == nil {
			return nil
		}
		if list, ok := value.([]any); ok {
			var errs []validationError
			for _, item := range list {
				errs = append(errs, validateInputValue(typed.OfType, item, loc)...)
			}
			return errs
		}
		return validateInputValue(typed.OfType, value, loc)
	case *schema.InputObject:
		if value == nil {
			return nil
		}
		return validateInputObjectValue(typed, value, loc)
	case *schema.Enum:
		if value == nil {
			return nil
		}
		name, ok := value.(enumLiteral)
		if !ok {
			return []validationError{newValidationError(loc,
				`Enum "%s" cannot represent non-string value: %v.`, typed.Name(), value)}
		}
		for _, v := range typed.Values {
			if v.Name == string(name) {
				return nil
			}
		}
		return []validationError{newValidationError(loc,
			`Value "%s" does not exist in "%s" enum.`, name, typed.Name())}
	case *schema.Scalar:
		if value == nil {
			return nil
		}
		if typed.ParseLiteral != nil {
			if _, err := coerceLiteralScalarInput(typed, value); err != nil && !errors.Is(err, errUnboundLiteralVariable) {
				return []validationError{newValidationError(loc, "Invalid %s literal: %s", typed.Name(), err)}
			}
			return nil
		}
		return validateScalarLiteral(typed.TypeName, value, loc)
	default:
		return nil
	}
}

func validateInputObjectValue(io *schema.InputObject, value any, loc core.Location) []validationError {
	obj, ok := value.(map[string]any)
	if !ok {
		return []validationError{newValidationError(loc,
			`Expected value of type "%s" to be an object.`, io.Name())}
	}
	var errs []validationError

	for name := range obj {
		if _, exists := io.Fields[name]; !exists {
			errs = append(errs, newValidationError(loc,
				`Field "%s" is not defined by type "%s".`, name, io.Name()))
		}
	}

	for name, field := range io.Fields {
		raw, present := obj[name]
		if !present {
			if field.DefaultValue == nil {
				if _, required := field.Type.(*schema.NonNull); required {
					errs = append(errs, newValidationError(loc,
						`Field "%s.%s" of required type "%s" was not provided.`, io.Name(), name, typeString(field.Type)))
				}
			}
			continue
		}
		errs = append(errs, validateInputValue(field.Type, raw, loc)...)
	}

	if io.IsOneOf && len(obj) != 1 {
		errs = append(errs, newValidationError(loc,
			`OneOf Input Object "%s" must specify exactly one field.`, io.Name()))
	}

	return errs
}

func validateScalarLiteral(typeName string, value any, loc core.Location) []validationError {
	switch typeName {
	case "Int":
		var n int64
		switch v := value.(type) {
		case int:
			n = int64(v)
		case int64:
			n = v
		default:
			return []validationError{newValidationError(loc, `Int cannot represent non-integer value: %v.`, value)}
		}
		if !inGraphQLIntRange(n) {
			return []validationError{newValidationError(loc, `Int cannot represent non 32-bit signed integer value: %d.`, n)}
		}
		return nil
	case "Float":
		switch value.(type) {
		case int, int64, float64:
			return nil
		}
		return []validationError{newValidationError(loc, `Float cannot represent non numeric value: %v.`, value)}
	case "Boolean":
		if _, ok := value.(bool); ok {
			return nil
		}
		return []validationError{newValidationError(loc, `Boolean cannot represent a non boolean value: %v.`, value)}
	case "String":
		if _, ok := value.(string); ok {
			return nil
		}
		return []validationError{newValidationError(loc, `String cannot represent a non string value: %v.`, value)}
	case "ID":
		switch value.(type) {
		case string, int, int64:
			return nil
		}
		return []validationError{newValidationError(loc, `ID cannot represent value: %v.`, value)}
	default:
		return nil // custom scalar: representation is decided by its Parse function
	}
}

func isInputType(t schema.Type) bool {
	switch innerNamedType(t).(type) {
	case *schema.Scalar, *schema.Enum, *schema.InputObject:
		return true
	default:
		return false
	}
}

func variableTypeAllowed(declared string, expected string) bool {
	if declared == expected {
		return true
	}
	if strings.HasSuffix(expected, "!") {
		return strings.HasSuffix(declared, "!") && variableTypeAllowed(strings.TrimSuffix(declared, "!"), strings.TrimSuffix(expected, "!"))
	}
	if strings.HasSuffix(declared, "!") {
		return variableTypeAllowed(strings.TrimSuffix(declared, "!"), expected)
	}
	if strings.HasPrefix(expected, "[") {
		return strings.HasPrefix(declared, "[") && strings.HasSuffix(declared, "]") && strings.HasSuffix(expected, "]") && variableTypeAllowed(declared[1:len(declared)-1], expected[1:len(expected)-1])
	}
	return false
}

var looseTypeNameReplacer = strings.NewReplacer("[", "", "]", "", "!", "")

func looseTypeName(typeName string) string {
	return strings.TrimSpace(looseTypeNameReplacer.Replace(typeName))
}

func rootObjectForKind(s *schema.Schema, kind operationKind) (*schema.Object, error) {
	switch kind {
	case operationQuery:
		if s.Query == nil {
			return nil, fmt.Errorf("schema has no query root")
		}
		return s.Query, nil
	case operationMutation:
		if s.Mutation == nil {
			return nil, fmt.Errorf("schema has no mutation root")
		}
		return s.Mutation, nil
	case operationSubscription:
		if s.Subscription == nil {
			return nil, fmt.Errorf("schema has no subscription root")
		}
		return s.Subscription, nil
	default:
		return nil, fmt.Errorf("unknown operation kind %q", kind)
	}
}

func isCompositeType(t schema.Type) bool {
	switch innerNamedType(t).(type) {
	case *schema.Object, *schema.Interface, *schema.Union:
		return true
	default:
		return false
	}
}

func isLeafType(t schema.Type) bool {
	switch innerNamedType(t).(type) {
	case *schema.Scalar, *schema.Enum:
		return true
	default:
		return false
	}
}

func innerNamedType(t schema.Type) schema.Type {
	for {
		switch x := t.(type) {
		case *schema.NonNull:
			t = x.OfType
		case *schema.List:
			t = x.OfType
		default:
			return t
		}
	}
}

func typeString(t schema.Type) string {
	if t == nil {
		return ""
	}
	return t.Name()
}
