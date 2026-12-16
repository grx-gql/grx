package exec

import (
	"errors"
	"fmt"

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
		if v.Value != nil && v.scalar != nil && v.scalar.ValueToLiteral != nil {
			return v.scalar.ValueToLiteral(v.Value)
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
