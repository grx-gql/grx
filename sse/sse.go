package sse

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/grx-gql/grx/core"
)

// Transport streams GraphQL subscription responses over Server-Sent Events.
// It is safe to share across requests.
type Transport struct {
	requestMatcher
	config Config
	active int64
}

// Config tunes an SSE transport.
type Config struct {
	// MaxActiveSubscriptions limits concurrent SSE streams on this transport.
	// Zero disables the limit.
	MaxActiveSubscriptions int64

	// MaxRequestBytes limits POST JSON bodies and GET query, variables, and
	// operationName parameter bytes combined. Zero disables the limit.
	MaxRequestBytes int64

	// MaxVariableBytes limits the JSON-encoded variables payload. Zero disables
	// the limit.
	MaxVariableBytes int64
}

// New returns a Transport ready to be registered with the server.
func New(cfg ...Config) *Transport {
	t := &Transport{}
	if len(cfg) > 0 {
		t.config = cfg[0]
	}
	return t
}

// ApplyServerLimits copies server-level request limits onto the transport when
// the transport did not set stricter local limits.
func (t *Transport) ApplyServerLimits(maxRequestBytes int64, maxVariableBytes int64) {
	if t == nil {
		return
	}
	if t.config.MaxRequestBytes == 0 {
		t.config.MaxRequestBytes = maxRequestBytes
	}
	if t.config.MaxVariableBytes == 0 {
		t.config.MaxVariableBytes = maxVariableBytes
	}
}

// Match is stateless. Give it a zero-size receiver so routing never copies
// the active counter while Serve updates it.
type requestMatcher struct{}

// Match reports whether r is asking for a text/event-stream response.
func (requestMatcher) Match(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return false
	}
	return core.ExplicitlyAccepts(r.Header.Values("Accept"), "text/event-stream")
}

// Serve runs the SSE response loop, forwarding each emitted Response as a
// "next" event and closing with a "complete" event when the stream ends.
func (t *Transport) Serve(w http.ResponseWriter, r *http.Request, executor core.Executor) {
	if t.config.MaxActiveSubscriptions > 0 {
		next := atomic.AddInt64(&t.active, 1)
		if next > t.config.MaxActiveSubscriptions {
			atomic.AddInt64(&t.active, -1)
			core.WriteJSON(w, http.StatusTooManyRequests, core.Response{Errors: []core.Error{{Message: "active SSE subscription limit exceeded"}}})
			return
		}
		defer atomic.AddInt64(&t.active, -1)
	}

	if err := limitPostSize(w, r, t.config.MaxRequestBytes); err != nil {
		core.WriteJSON(w, http.StatusRequestEntityTooLarge, core.Response{Errors: []core.Error{{Message: err.Error()}}})
		return
	}

	body, err := readRequest(r, t.config)
	if err != nil {
		status := http.StatusBadRequest
		if t.config.MaxRequestBytes > 0 && requestBodyTooLarge(err) {
			status = http.StatusRequestEntityTooLarge
		}
		core.WriteJSON(w, status, core.Response{Errors: []core.Error{{Message: err.Error()}}})
		return
	}

	if _, ok := w.(http.Flusher); !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	header := w.Header()
	// Allocate the four values together. Each slice has its own capacity
	// so middleware can append to a header without overwriting another.
	values := [...]string{"text/event-stream", "no-cache, no-transform", "keep-alive", "no"}
	header["Content-Type"] = values[0:1:1]
	header["Cache-Control"] = values[1:2:2]
	header["Connection"] = values[2:3:3]
	header["X-Accel-Buffering"] = values[3:4:4]
	w.WriteHeader(http.StatusOK)
	controller := http.NewResponseController(w)
	if err := controller.Flush(); err != nil {
		return
	}

	// Only this handler cancels the child. Listen on the request itself so
	// subscriptions that never call Done need no extra notification channel.
	parent := r.Context()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stream, err := executor.Subscribe(ctx, core.Request{
		Query:         body.Query,
		OperationName: body.OperationName,
		Variables:     body.Variables,
	})
	if err != nil {
		if err := writeEvent(w, "next", core.Response{Errors: []core.Error{{Message: err.Error()}}}); err != nil {
			return
		}
		writeComplete(w)
		return
	}

	for {
		select {
		case <-parent.Done():
			return
		case res, open := <-stream:
			if !open {
				writeComplete(w)
				return
			}
			if err := writeEvent(w, "next", res); err != nil {
				return
			}
			if err := controller.Flush(); err != nil {
				return
			}
		}
	}
}

func readRequest(r *http.Request, config Config) (core.GraphQLBody, error) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		return core.GraphQLBody{}, fmt.Errorf("method %s not allowed for SSE", r.Method)
	}
	var body core.GraphQLBody
	var err error
	if r.Method == http.MethodGet {
		body, err = streamQuery(r.URL, config.MaxRequestBytes)
	} else {
		body, err = streamBody(r)
	}
	if err != nil {
		return body, err
	}
	if body.Query == "" {
		return body, fmt.Errorf("missing GraphQL query")
	}
	if err := validateVariableBytes(body.Variables, config.MaxVariableBytes); err != nil {
		return body, err
	}
	return body, nil
}

// Use stack storage for ordinary GraphQL parameters. Delegate encoded keys,
// duplicate keys and malformed pairs to net/url for its first-value semantics.
// With a byte limit, reuse the same decoded parameters for the size check.
func streamQuery(u *url.URL, max int64) (core.GraphQLBody, error) {
	if max > 0 {
		q := u.Query()
		size := int64(len(q.Get("query")) + len(q.Get("variables")) + len(q.Get("operationName")))
		if size > max {
			return core.GraphQLBody{}, fmt.Errorf("request exceeds %d byte limit", max)
		}
		return core.DecodeGraphQLParameters(q)
	}

	values := make(url.Values, 4)
	for pair := range strings.SplitSeq(u.RawQuery, "&") {
		key, raw, _ := strings.Cut(pair, "=")
		switch key {
		case "query", "operationName", "variables", "extensions":
		default:
			return core.DecodeGraphQLParameters(u.Query())
		}
		if values.Has(key) || strings.Contains(raw, ";") {
			return core.DecodeGraphQLParameters(u.Query())
		}
		v, err := url.QueryUnescape(raw)
		if err != nil {
			return core.DecodeGraphQLParameters(u.Query())
		}
		values[key] = []string{v}
	}
	return core.DecodeGraphQLParameters(values)
}

// A small, known-length subscription can be decoded without a streaming
// decoder's read buffer. Leave large and chunked requests on the streaming path.
func streamBody(r *http.Request) (core.GraphQLBody, error) {
	if r.ContentLength <= 0 || r.ContentLength > 4096 {
		return core.DecodeGraphQLBody(r)
	}
	buf := make([]byte, r.ContentLength)
	n, err := r.Body.Read(buf)
	if err != nil && err != io.EOF {
		return core.GraphQLBody{}, fmt.Errorf("invalid GraphQL JSON body: %w", err)
	}
	var body core.GraphQLBody
	if int64(n) == r.ContentLength && json.Unmarshal(buf, &body) == nil {
		return body, nil
	}
	// Preserve DecodeGraphQLBody's first-value semantics and diagnostics.
	// Replay a partial read without waiting for the rest of the declared
	// length if the first JSON value is already complete.
	replay := &http.Request{Body: io.NopCloser(io.MultiReader(bytes.NewReader(buf[:n]), r.Body))}
	return core.DecodeGraphQLBody(replay)
}

func limitPostSize(w http.ResponseWriter, r *http.Request, max int64) error {
	if max <= 0 || r.Method != http.MethodPost {
		return nil
	}
	if r.ContentLength > max {
		return fmt.Errorf("request exceeds %d byte limit", max)
	}
	r.Body = http.MaxBytesReader(w, r.Body, max)
	return nil
}

func requestBodyTooLarge(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "request body too large") ||
		(strings.Contains(msg, "request exceeds") && strings.Contains(msg, "byte limit"))
}

func validateVariableBytes(variables map[string]any, max int64) error {
	if max <= 0 || len(variables) == 0 {
		return nil
	}
	raw, err := json.Marshal(variables)
	if err != nil {
		return fmt.Errorf("invalid GraphQL variables: %s", err.Error())
	}
	if int64(len(raw)) > max {
		return fmt.Errorf("GraphQL variables exceed %d byte limit", max)
	}
	return nil
}

var eventBuffers = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func writeEvent(w http.ResponseWriter, event string, payload any) error {
	// Encode directly into the frame. Encoder supplies the first newline.
	frame := eventBuffers.Get().(*bytes.Buffer)
	frame.Reset()
	if event != "" {
		frame.WriteString("event: ")
		frame.WriteString(event)
		frame.WriteByte('\n')
	}
	frame.WriteString("data: ")
	if err := json.NewEncoder(frame).Encode(payload); err != nil {
		frame.Reset()
		frame.WriteString("event: next\ndata: " + `{"errors":[{"message":"failed to encode payload"}]}` + "\n")
	}
	frame.WriteByte('\n')
	err := writeFrame(w, frame.Bytes())
	// Do not retain large subscription payloads between requests.
	if frame.Cap() <= 4096 {
		eventBuffers.Put(frame)
	}
	return err
}

func writeFrame(w http.ResponseWriter, frame []byte) error {
	n, err := w.Write(frame)
	if err != nil {
		return err
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	return nil
}

var completeFrame = []byte("event: complete\ndata: \n\n")

func writeComplete(w http.ResponseWriter) {
	if err := writeFrame(w, completeFrame); err != nil {
		return
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		return
	}
}
