package exec

import (
	"errors"
	"fmt"
	"math"
	"reflect"
)

func coerceBuiltInScalar(typeName string, value any) (any, error) {
	if value == nil {
		return nil, nil
	}
	raw := reflect.ValueOf(value)
	for raw.IsValid() && raw.Kind() == reflect.Pointer {
		if raw.IsNil() {
			return nil, nil
		}
		value = raw.Elem().Interface()
		raw = reflect.ValueOf(value)
	}
	switch typeName {
	case "Int":
		return coerceIntOutput(value)
	case "Float":
		return coerceFloatOutput(value)
	case "Boolean":
		if _, ok := value.(bool); ok {
			return value, nil
		}
		if raw.Kind() == reflect.Bool {
			return raw.Bool(), nil
		}
		return nil, fmt.Errorf("cannot serialize %T as Boolean", value)
	case "String":
		if _, ok := value.(string); ok {
			return value, nil
		}
		if raw.Kind() == reflect.String {
			return raw.String(), nil
		}
		return nil, fmt.Errorf("cannot serialize %T as String", value)
	case "ID":
		return coerceIDOutput(value)
	default:
		return value, nil
	}
}

func coerceBuiltInScalarOutput(value any) (any, error) {
	switch value.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, bool, string:
		return value, nil
	default:
		return value, nil
	}
}

func coerceInt64Output(value int64) (any, error) {
	if value < math.MinInt32 || value > math.MaxInt32 {
		return nil, fmt.Errorf("integer overflow")
	}
	return int(value), nil
}

func coerceIntOutput(value any) (any, error) {
	switch typed := value.(type) {
	case int:
		if typed < math.MinInt32 || typed > math.MaxInt32 {
			return nil, fmt.Errorf("integer overflow")
		}
		return value, nil
	case int8:
		return int(typed), nil
	case int16:
		return int(typed), nil
	case int32:
		return int(typed), nil
	case int64:
		return coerceInt64Output(typed)
	case uint, uint8, uint16, uint32, uint64:
		raw := reflect.ValueOf(value).Uint()
		if raw > uint64(math.MaxInt32) {
			return nil, fmt.Errorf("integer overflow")
		}
		return int(raw), nil
	default:
		if raw := reflect.ValueOf(value); raw.CanInt() {
			return coerceInt64Output(raw.Int())
		}
		return nil, fmt.Errorf("cannot serialize %T as Int", value)
	}
}

var errNonFiniteFloat = errors.New("Float value must be finite")

func isFiniteFloat(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func widenFloat32(value float32) (any, error) {
	if !isFiniteFloat(float64(value)) {
		return nil, errNonFiniteFloat
	}
	return float64(value), nil
}

func coerceFloatOutput(value any) (any, error) {
	switch typed := value.(type) {
	case float32:
		return widenFloat32(typed)
	case float64:
		if !isFiniteFloat(typed) {
			return nil, errNonFiniteFloat
		}
		return value, nil
	case int, int8, int16, int32, int64:
		return float64(reflect.ValueOf(value).Int()), nil
	case uint, uint8, uint16, uint32, uint64:
		return float64(reflect.ValueOf(value).Uint()), nil
	default:
		if raw := reflect.ValueOf(value); raw.CanFloat() {
			return coerceFloatOutput(raw.Float())
		}
		return nil, fmt.Errorf("cannot serialize %T as Float", value)
	}
}

func coerceIDOutput(value any) (any, error) {
	switch value.(type) {
	case string:
		return value, nil
	case int, int8, int16, int32, int64:
		return fmt.Sprint(reflect.ValueOf(value).Int()), nil
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprint(reflect.ValueOf(value).Uint()), nil
	default:
		return nil, fmt.Errorf("cannot serialize %T as ID", value)
	}
}
