package core

import (
	"bytes"
	"encoding/json"
	"sync"
)

var responseDataBufPool = sync.Pool{
	New: func() any { return new(bytes.Buffer) },
}

// MarshalJSON emits a GraphQL-shaped JSON response. Execution errors that
// fully null the operation result use [Response.DataNull] with nil Data so the
// wire format includes "data":null; failures before execution omit the key.
func (r Response) MarshalJSON() ([]byte, error) {
	// Success-only hot path avoids json.Marshal(aux) reallocating Data bytes.
	if len(r.Incremental) == 0 && len(r.Extensions) == 0 && r.HasNext == nil && len(r.Errors) == 0 {
		if oo, ok := r.Data.(*OrderedObject); ok {
			if r.DataNull {
				const nullData = `{"data":null}`
				return []byte(nullData), nil
			}
			buf := responseDataBufPool.Get().(*bytes.Buffer)
			buf.Reset()
			defer responseDataBufPool.Put(buf)

			if oo == nil {
				buf.WriteString(`{"data":null}`)
			} else {
				buf.Grow(1024)
				buf.WriteString(`{"data":`)
				if err := oo.writeJSONObject(buf); err != nil {
					return nil, err
				}
				buf.WriteByte('}')
			}
			return append([]byte(nil), buf.Bytes()...), nil
		}
	}

	if len(r.Incremental) > 0 {
		return marshalIncrementalResponse(r)
	}

	aux := struct {
		Data        json.RawMessage      `json:"data,omitempty"`
		Errors      []Error              `json:"errors,omitempty"`
		Incremental []IncrementalPayload `json:"incremental,omitempty"`
		HasNext     *bool                `json:"hasNext,omitempty"`
		Extensions  map[string]any       `json:"extensions,omitempty"`
	}{
		Errors:      r.Errors,
		Incremental: r.Incremental,
		HasNext:     r.HasNext,
		Extensions:  r.Extensions,
	}
	switch {
	case r.Data != nil:
		b, err := json.Marshal(r.Data)
		if err != nil {
			return nil, err
		}
		aux.Data = b
	case r.DataNull:
		aux.Data = json.RawMessage("null")
	default:
	}

	return json.Marshal(&aux)
}

// UnmarshalJSON decodes GraphQL envelopes including explicit data:null.
func (r *Response) UnmarshalJSON(b []byte) error {
	// A missing key leaves the marker untouched. Explicit null replaces it with nil.
	type missingData struct{}
	type wireResponse Response
	decoded := wireResponse{Data: missingData{}}
	if err := json.Unmarshal(b, &decoded); err != nil {
		return err
	}
	decoded.DataNull = decoded.Data == nil
	if _, missing := decoded.Data.(missingData); missing {
		decoded.Data = nil
	}
	*r = Response(decoded)
	return nil
}
