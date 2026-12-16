package schema

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Literal is a constant GraphQL input. Its concrete type distinguishes enum
// tokens from quoted strings and integers from floating-point numbers.
type Literal interface{ graphqlLiteral() }

type (
	NullLiteral    struct{}
	StringLiteral  string
	EnumLiteral    string
	IntLiteral     int64
	FloatLiteral   float64
	BooleanLiteral bool
	ListLiteral    []Literal
	ObjectLiteral  map[string]Literal
)

func (NullLiteral) graphqlLiteral()    {}
func (StringLiteral) graphqlLiteral()  {}
func (EnumLiteral) graphqlLiteral()    {}
func (IntLiteral) graphqlLiteral()     {}
func (FloatLiteral) graphqlLiteral()   {}
func (BooleanLiteral) graphqlLiteral() {}
func (ListLiteral) graphqlLiteral()    {}
func (ObjectLiteral) graphqlLiteral()  {}

func validLiteralName(name string) bool {
	for i, r := range name {
		if r != '_' && !(r >= 'A' && r <= 'Z') && !(r >= 'a' && r <= 'z') && !(i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return name != ""
}

// FormatLiteral prints a constant with deterministic object field order.
func FormatLiteral(literal Literal) (string, error) {
	return formatLiteral(literal, nil)
}

type literalContainer struct {
	pointer uintptr
	length  int
}

func formatLiteral(literal Literal, parents []literalContainer) (string, error) {
	switch literal.(type) {
	case ListLiteral, ObjectLiteral:
		v := reflect.ValueOf(literal)
		id := literalContainer{v.Pointer(), v.Len()}
		for _, parent := range parents {
			if parent == id {
				return "", fmt.Errorf("cyclic GraphQL literal")
			}
		}
		parents = append(parents, id)
	}
	switch v := literal.(type) {
	case NullLiteral:
		return "null", nil
	case StringLiteral:
		if !utf8.ValidString(string(v)) {
			return "", fmt.Errorf("invalid UTF-8 in string literal")
		}
		quoted, err := json.Marshal(string(v))
		return string(quoted), err
	case EnumLiteral:
		if !validLiteralName(string(v)) || v == "true" || v == "false" || v == "null" {
			return "", fmt.Errorf("invalid enum literal %q", v)
		}
		return string(v), nil
	case IntLiteral:
		return strconv.FormatInt(int64(v), 10), nil
	case FloatLiteral:
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return "", fmt.Errorf("invalid float literal %v", v)
		}
		text := strconv.FormatFloat(float64(v), 'g', -1, 64)
		if !strings.ContainsAny(text, ".eE") {
			text += ".0"
		}
		return text, nil
	case BooleanLiteral:
		return strconv.FormatBool(bool(v)), nil
	case ListLiteral:
		items := make([]string, len(v))
		for i, item := range v {
			text, err := formatLiteral(item, parents)
			if err != nil {
				return "", fmt.Errorf("item %d: %w", i, err)
			}
			items[i] = text
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	case ObjectLiteral:
		fields := make([]string, 0, len(v))
		for name, item := range v {
			if !validLiteralName(name) {
				return "", fmt.Errorf("invalid input field name %q", name)
			}
			text, err := formatLiteral(item, parents)
			if err != nil {
				return "", fmt.Errorf("field %s: %w", name, err)
			}
			fields = append(fields, name+": "+text)
		}
		sort.Strings(fields)
		return "{" + strings.Join(fields, ", ") + "}", nil
	default:
		return "", fmt.Errorf("expected a GraphQL literal, got %T", literal)
	}
}

// FormatLiteral converts a Go scalar value to its configured GraphQL literal.
func (s *Scalar) FormatLiteral(value any) (string, error) {
	if s.ValueToLiteral == nil {
		return "", fmt.Errorf("scalar %s has no ValueToLiteral function", s.Name())
	}
	literal, err := s.ValueToLiteral(value)
	if err != nil {
		return "", fmt.Errorf("scalar %s: %w", s.Name(), err)
	}
	return FormatLiteral(literal)
}

func inputScalar(typ Type) *Scalar {
	if required, ok := typ.(*NonNull); ok {
		typ = required.OfType
	}
	scalar, _ := typ.(*Scalar)
	return scalar
}

func validateScalarDefault(typ Type, value any) error {
	if required, ok := typ.(*NonNull); ok {
		if value == nil {
			return fmt.Errorf("expected non-null %s", required.Name())
		}
		typ = required.OfType
	}
	if value == nil {
		return nil
	}
	if list, ok := typ.(*List); ok {
		items := reflect.ValueOf(value)
		if items.Kind() != reflect.Array && items.Kind() != reflect.Slice {
			return validateScalarDefault(list.OfType, value)
		}
		for i := 0; i < items.Len(); i++ {
			if err := validateScalarDefault(list.OfType, items.Index(i).Interface()); err != nil {
				return fmt.Errorf("item %d: %w", i, err)
			}
		}
		return nil
	}
	s, _ := typ.(*Scalar)
	if s == nil {
		return nil
	}
	if s.ValueToLiteral != nil {
		literal, err := s.ValueToLiteral(value)
		if err != nil {
			return err
		}
		if _, err := FormatLiteral(literal); err != nil {
			return err
		}
		if _, null := literal.(NullLiteral); null {
			return fmt.Errorf("non-null default converted to null")
		}
		if s.ParseLiteral != nil {
			if _, err := s.ParseLiteral(literal); err != nil {
				return err
			}
		}
		return nil
	}
	v := reflect.ValueOf(value)
	switch s.Name() {
	case "Int":
		if !v.CanInt() || v.Int() < math.MinInt32 || v.Int() > math.MaxInt32 {
			return fmt.Errorf("expected a signed 32-bit integer")
		}
	case "Float":
		if !v.CanInt() && (!v.CanFloat() || math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0)) {
			return fmt.Errorf("expected a finite number")
		}
	case "String":
		if v.Kind() != reflect.String {
			return fmt.Errorf("expected a string")
		}
	case "Boolean":
		if v.Kind() != reflect.Bool {
			return fmt.Errorf("expected a boolean")
		}
	case "ID":
		if v.Kind() != reflect.String && !v.CanInt() && !v.CanUint() {
			return fmt.Errorf("expected a string or integer")
		}
	}
	return nil
}

func printScalarDefault(s *Scalar, value any) string {
	text, err := s.FormatLiteral(value)
	if err != nil {
		panic(fmt.Errorf("cannot print %s default: %w", s.Name(), err))
	}
	return text
}
