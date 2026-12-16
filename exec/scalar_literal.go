package exec

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/grx-gql/grx/schema"
)

var errUnboundLiteralVariable = errors.New("unbound variable in scalar literal")

// Build a fresh tree only for custom scalar hooks. Hooks never see containers
// shared with the document cache or the caller's variables.
func scalarLiteral(raw any) (schema.Literal, error) {
	switch v := raw.(type) {
	case nil:
		return schema.NullLiteral{}, nil
	case enumLiteral:
		return schema.EnumLiteral(v), nil
	case string:
		return schema.StringLiteral(v), nil
	case bool:
		return schema.BooleanLiteral(v), nil
	case int:
		return schema.IntLiteral(v), nil
	case int64:
		return schema.IntLiteral(v), nil
	case float64:
		return schema.FloatLiteral(v), nil
	case variableRef:
		if !v.HasValue {
			return nil, errUnboundLiteralVariable
		}
		if v.source != nil {
			return variableLiteral(v.source.inputType, v.source.raw, v.Value)
		}
		return scalarLiteral(v.Value)
	case []any:
		items := make(schema.ListLiteral, len(v))
		for i, item := range v {
			literal, err := scalarLiteral(item)
			if err != nil {
				return nil, err
			}
			items[i] = literal
		}
		return items, nil
	case map[string]any:
		fields := make(schema.ObjectLiteral, len(v))
		for name, item := range v {
			literal, err := scalarLiteral(item)
			if err != nil {
				return nil, err
			}
			fields[name] = literal
		}
		return fields, nil
	default:
		return nil, fmt.Errorf("cannot convert %T to a GraphQL literal", raw)
	}
}

// Preserve the original variable shape inside a custom scalar literal. Input
// coercion may have filled absent fields or wrapped a singleton in a list.
func variableLiteral(typ schema.Type, raw, value any) (schema.Literal, error) {
	if typ == nil {
		return scalarLiteral(raw) // An operation default is already literal syntax.
	}
	if value == nil {
		return schema.NullLiteral{}, nil
	}
	if required, ok := typ.(*schema.NonNull); ok {
		typ = required.OfType
	}
	switch input := typ.(type) {
	case *schema.Scalar:
		if input.ValueToLiteral != nil {
			return input.ValueToLiteral(value)
		}
	case *schema.Enum:
		if name, ok := raw.(string); ok {
			return schema.EnumLiteral(name), nil
		}
		name, err := input.Serialize(value)
		if err != nil {
			return nil, err
		}
		return schema.EnumLiteral(name.(string)), nil
	case *schema.List:
		items := value.([]any)
		original := reflect.ValueOf(raw)
		if original.Kind() != reflect.Slice && original.Kind() != reflect.Array {
			return variableLiteral(input.OfType, raw, items[0])
		}
		result := make(schema.ListLiteral, len(items))
		for i, item := range items {
			literal, err := variableLiteral(input.OfType, original.Index(i).Interface(), item)
			if err != nil {
				return nil, fmt.Errorf("list item %d: %w", i, err)
			}
			result[i] = literal
		}
		return result, nil
	case *schema.InputObject:
		fields := raw.(map[string]any)
		values := value.(map[string]any)
		result := make(schema.ObjectLiteral, len(fields))
		for name, item := range fields {
			literal, err := variableLiteral(input.Fields[name].Type, item, values[name])
			if err != nil {
				return nil, fmt.Errorf("input field %q: %w", name, err)
			}
			result[name] = literal
		}
		return result, nil
	}
	return scalarLiteral(value)
}

func coerceLiteralScalarInput(scalar *schema.Scalar, raw any) (any, error) {
	if raw == nil || scalar.ParseLiteral == nil {
		return coerceBuiltinScalarInput(scalar, raw)
	}
	literal, err := scalarLiteral(raw)
	if err != nil {
		return nil, err
	}
	return scalar.ParseLiteral(literal)
}

func coerceOperationDefaultScalar(scalar *schema.Scalar, raw any) (any, error) {
	if scalar.ParseLiteral != nil {
		return coerceLiteralScalarInput(scalar, raw)
	}
	return coerceVariableScalarInput(scalar, raw)
}
