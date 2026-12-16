package schema

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

func writeDirectiveDefinitions(b *strings.Builder, definitions map[string]*DirectiveDefinition) {
	names := make([]string, 0, len(definitions))
	for name := range definitions {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		definition := definitions[name]
		writeDescription(b, definition.Description)
		fmt.Fprintf(b, "directive @%s", name)
		if len(definition.Args) > 0 {
			b.WriteByte('(')
			for i, arg := range definition.Args {
				if i > 0 {
					b.WriteString(", ")
				}
				writeInputValue(b, arg, definitions)
			}
			b.WriteByte(')')
		}
		if definition.IsRepeatable {
			b.WriteString(" repeatable")
		}
		fmt.Fprintf(b, " on %s\n\n", strings.Join(definition.Locations, " | "))
	}
}

func writeInputValue(b *strings.Builder, value InputValue, definitions map[string]*DirectiveDefinition) {
	if value.Description != "" {
		fmt.Fprintf(b, "%s ", strconv.Quote(value.Description))
	}
	fmt.Fprintf(b, "%s: %s", value.Name, value.Type.Name())
	if value.DefaultValue != nil {
		fmt.Fprintf(b, " = %s", formatDirectiveValue(value.DefaultValue, value.Type))
	}
	if value.IsDeprecated && !hasAppliedDirective(value.Directives, "deprecated") {
		b.WriteString(" @deprecated")
		if value.DeprecationReason != nil {
			fmt.Fprintf(b, "(reason: %s)", strconv.Quote(*value.DeprecationReason))
		}
	}
	writeAppliedDirectives(b, value.Directives, definitions)
}

func writeAppliedDirectives(b *strings.Builder, directives []AppliedDirective, definitions map[string]*DirectiveDefinition) {
	for _, directive := range directives {
		fmt.Fprintf(b, " @%s", directive.Name)
		if len(directive.Args) == 0 {
			continue
		}
		names := make([]string, 0, len(directive.Args))
		for name := range directive.Args {
			names = append(names, name)
		}
		sort.Strings(names)
		b.WriteByte('(')
		for i, name := range names {
			if i > 0 {
				b.WriteString(", ")
			}
			var typ Type
			if definition := definitions[directive.Name]; definition != nil {
				for _, arg := range definition.Args {
					if arg.Name == name {
						typ = arg.Type
						break
					}
				}
			}
			fmt.Fprintf(b, "%s: %s", name, formatDirectiveValue(directive.Args[name], typ))
		}
		b.WriteByte(')')
	}
}

func hasAppliedDirective(directives []AppliedDirective, name string) bool {
	for _, directive := range directives {
		if directive.Name == name {
			return true
		}
	}
	return false
}

func formatDirectiveValue(value any, typ Type) string {
	literal, ok := formatSDLLiteral(value, typ)
	if !ok {
		panic(fmt.Sprintf("cannot print SDL directive value of type %T", value))
	}
	return literal
}

func formatSDLLiteral(value any, typ Type) (string, bool) {
	if value == nil {
		return "null", true
	}
	switch t := typ.(type) {
	case *NonNull:
		return formatSDLLiteral(value, t.OfType)
	case *List:
		if _, list := value.([]any); !list {
			raw := reflect.ValueOf(value)
			if raw.Kind() != reflect.Slice && raw.Kind() != reflect.Array {
				return formatSDLLiteral(value, t.OfType)
			}
			return formatSDLList(t.OfType, raw.Len(), func(i int) any { return raw.Index(i).Interface() })
		}
	case *Enum:
		// A registered string may be the backing value of another member.
		if t.nameByValue != nil {
			if name, ok := t.nameByValue[enumValueKey(value)]; ok {
				return name, true
			}
		}
		name, ok := value.(string)
		return name, ok
	}
	if scalar, ok := typ.(*Scalar); ok && scalar.ValueToLiteral != nil {
		return printScalarDefault(scalar, value), true
	}

	switch value := value.(type) {
	case []any:
		var itemType Type
		if list, ok := typ.(*List); ok {
			itemType = list.OfType
		}
		return formatSDLList(itemType, len(value), func(i int) any { return value[i] })
	case map[string]any:
		names := make([]string, 0, len(value))
		for name := range value {
			names = append(names, name)
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for i, name := range names {
			var fieldType Type
			if input, ok := typ.(*InputObject); ok && input.Fields[name] != nil {
				fieldType = input.Fields[name].Type
			}
			part, ok := formatSDLLiteral(value[name], fieldType)
			if !ok {
				return "", false
			}
			parts[i] = name + ": " + part
		}
		return "{" + strings.Join(parts, ", ") + "}", true
	default:
		return formatSDLDefault(value)
	}
}

func formatSDLList(itemType Type, count int, itemAt func(int) any) (string, bool) {
	if count == 0 {
		return "[]", true
	}
	var b strings.Builder
	b.Grow(2 + 5*count)
	b.WriteByte('[')
	for i := range count {
		part, ok := formatSDLLiteral(itemAt(i), itemType)
		if !ok {
			return "", false
		}
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(part)
	}
	b.WriteByte(']')
	return b.String(), true
}
