package exec

import (
	"math"
	"reflect"
	"sort"
	"strconv"

	"github.com/grx-gql/grx/schema"
)

type resolverKey struct {
	field  *schema.Field
	source any
	args   string
}

// Keep source type and identity intact for the lifetime of this request.
// Only argument containers need structural, order-independent encoding.
func resolverCacheKey(field *schema.Field, source any, args map[string]any) (resolverKey, bool) {
	key := resolverKey{field: field}
	if source != nil {
		identity, ok := sourceIdentity(source)
		if !ok {
			return resolverKey{}, false
		}
		key.source = identity
	}
	if len(args) == 0 {
		if args != nil {
			key.args = "{}"
		}
		return key, true
	}
	var scratch [256]byte
	encoded, ok := appendResolverCacheValue(scratch[:0], args)
	if !ok {
		return resolverKey{}, false
	}
	key.args = string(encoded)
	return key, true
}

// Only return comparable identities. Function pointers identify code, not
// captured values. Go also compares positive and negative zero as equal.
func sourceIdentity(source any) (any, bool) {
	v := reflect.ValueOf(source)
	switch v.Kind() {
	case reflect.Map:
		// A Value obtained directly from the interface retains the map and its type.
		return v, true
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsNaN(f) || (f == 0 && math.Signbit(f)) {
			return nil, false
		}
	case reflect.Pointer, reflect.UnsafePointer, reflect.Chan, reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
	default:
		return nil, false
	}
	return source, true
}

func appendResolverCacheValue(dst []byte, value any) ([]byte, bool) {
	switch typed := value.(type) {
	case nil:
		return append(dst, 'n'), true
	case bool:
		if typed {
			return append(dst, 't'), true
		}
		return append(dst, 'f'), true
	case string:
		return appendResolverString(dst, typed), true
	case int, int8, int16, int32, int64:
		raw := reflect.ValueOf(typed)
		dst = append(dst, byte(raw.Kind()))
		dst = strconv.AppendInt(dst, raw.Int(), 10)
		return append(dst, ';'), true
	case uint, uint8, uint16, uint32, uint64:
		raw := reflect.ValueOf(typed)
		dst = append(dst, byte(raw.Kind()))
		dst = strconv.AppendUint(dst, raw.Uint(), 10)
		return append(dst, ';'), true
	case float32:
		dst = append(dst, byte(reflect.Float32))
		dst = strconv.AppendUint(dst, uint64(math.Float32bits(typed)), 16)
		return append(dst, ';'), true
	case float64:
		dst = append(dst, byte(reflect.Float64))
		dst = strconv.AppendUint(dst, math.Float64bits(typed), 16)
		return append(dst, ';'), true
	case []any:
		if typed == nil {
			return append(dst, 'L'), true
		}
		dst = append(dst, '[')
		for _, item := range typed {
			var ok bool
			dst, ok = appendResolverCacheValue(dst, item)
			if !ok {
				return nil, false
			}
		}
		return append(dst, ']'), true
	case map[string]any:
		if typed == nil {
			return append(dst, 'M'), true
		}
		var local [8]string
		keys := local[:0]
		if len(typed) > len(local) {
			keys = make([]string, 0, len(typed))
		}
		for key := range typed {
			keys = append(keys, key)
		}
		if len(keys) > 1 {
			sort.Strings(keys)
		}
		dst = append(dst, '{')
		for _, key := range keys {
			dst = appendResolverString(dst, key)
			var ok bool
			dst, ok = appendResolverCacheValue(dst, typed[key])
			if !ok {
				return nil, false
			}
		}
		return append(dst, '}'), true
	default:
		return nil, false
	}
}

func appendResolverString(dst []byte, value string) []byte {
	dst = append(dst, 's')
	dst = strconv.AppendInt(dst, int64(len(value)), 10)
	dst = append(dst, ':')
	return append(dst, value...)
}
