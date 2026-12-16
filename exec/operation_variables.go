package exec

import (
	"strings"

	"github.com/grx-gql/grx/schema"
)

// The source is shared by all references in one operation. Each binding
// still receives its own copy of mutable values.
type operationVariable struct {
	inputType schema.Type
	raw       any
	value     any
}

// coerceOperationVariables checks the selected operation before any resolver
// runs. References carry their coerced state through argument completion.
func coerceOperationVariables(s *schema.Schema, doc document, provided map[string]any) (document, error) {
	if len(doc.Variables) == 0 {
		return doc, nil
	}
	values := make(map[string]any, len(doc.Variables))
	for _, name := range doc.Variables {
		definition := doc.VariableDefinitions[name]
		raw, supplied := provided[name]
		coerce := coerceVariableScalarInput
		if !supplied && definition.HasDefault {
			raw = definition.DefaultValue
			coerce = coerceOperationDefaultScalar
		}
		typeReference := doc.VariableTypes[name]
		required := strings.HasSuffix(typeReference, "!")
		if required && raw == nil {
			return document{}, newValidationError(definition.Location, `Variable "$%s" of required type "%s" must be provided and must not be null.`, name, typeReference)
		}
		if !supplied && !definition.HasDefault {
			continue
		}
		inputType := variableTypeFromReference(s, strings.TrimSuffix(typeReference, "!"))
		value, err := coerceInputValueUsing(inputType, raw, coerce)
		if err != nil {
			return document{}, newValidationError(definition.Location, `Variable "$%s" of type "%s": %s`, name, typeReference, err.Error())
		}
		if required && value == nil {
			return document{}, newValidationError(definition.Location, `Variable "$%s" of type "%s": expected non-null %s`, name, typeReference, typeReference)
		}
		source := &operationVariable{raw: raw, value: value}
		if supplied {
			source.inputType = inputType
		}
		values[name] = source
	}
	return bindOperationVariables(doc, values), nil
}

func coerceVariableScalarInput(scalar *schema.Scalar, raw any) (any, error) {
	if raw == nil {
		return nil, nil
	}
	value, err := coerceBuiltinScalarInput(scalar, raw)
	if err != nil {
		return nil, err
	}
	return scalar.Parse(cloneVariableInput(value))
}
