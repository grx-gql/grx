package sse

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grx-gql/grx/core"
)

type streamingExecutor struct {
	gotReq  core.Request
	source  chan core.Response
	subErr  error
	subOnce sync.Once
}

func newStreamingExecutor() *streamingExecutor {
	return &streamingExecutor{source: make(chan core.Response, 8)}
}

func (e *streamingExecutor) Execute(ctx context.Context, req core.Request) core.Response {
	return core.Response{Data: map[string]any{"executed": true}}
}

func (e *streamingExecutor) OperationKind(req core.Request) (core.OperationKind, error) {
	return core.OperationSubscription, nil
}

func (e *streamingExecutor) Subscribe(ctx context.Context, req core.Request) (<-chan core.Response, error) {
	e.subOnce.Do(func() { e.gotReq = req })
	if e.subErr != nil {
		return nil, e.subErr
	}
	out := make(chan core.Response)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case res, open := <-e.source:
				if !open {
					return
				}
				select {
				case <-ctx.Done():
					return
				case out <- res:
				}
			}
		}
	}()
	return out, nil
}

func sseRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("Accept", "text/event-stream")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

type sseEvent struct {
	Event string
	Data  string
}

func readSSEEvents(t *testing.T, body io.Reader, count int) []sseEvent {
	t.Helper()
	scanner := bufio.NewScanner(body)
	events := make([]sseEvent, 0, count)
	current := sseEvent{}
	deadline := time.After(5 * time.Second)
	for len(events) < count {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for SSE events; got %#v", events)
		default:
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				t.Fatalf("scan SSE: %v", err)
			}
			t.Fatalf("EOF waiting for event %d; got %#v", len(events)+1, events)
		}
		line := scanner.Text()
		if line == "" {
			if current.Event != "" || current.Data != "" {
				events = append(events, current)
				current = sseEvent{}
			}
			continue
		}
		if after, ok := strings.CutPrefix(line, "event: "); ok {
			current.Event = after
			continue
		}
		if after, ok := strings.CutPrefix(line, "data: "); ok {
			if current.Data != "" {
				current.Data += "\n" + after
			} else {
				current.Data = after
			}
		}
	}
	return events
}

func TestMatchRequiresEventStreamAccept(t *testing.T) {
	transport := New()
	postOK := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
	if !transport.Match(postOK) {
		t.Fatal("expected Match true for POST with Accept: text/event-stream")
	}

	postNoAccept := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
	if transport.Match(postNoAccept) {
		t.Fatal("expected Match false without Accept: text/event-stream")
	}

	getOK := sseRequest(http.MethodGet, "/graphql?query=subscription%20%7Bx%7D", nil)
	if !transport.Match(getOK) {
		t.Fatal("expected Match true for GET with Accept: text/event-stream")
	}

	put := sseRequest(http.MethodPut, "/graphql", nil)
	if transport.Match(put) {
		t.Fatal("expected Match false for PUT")
	}
}

func TestMatchEventStreamQuality(t *testing.T) {
	transport := New()
	for _, tc := range []struct {
		accept string
		want   bool
	}{
		{"text/event-stream;q=0.8", true},
		{"Text/Event-Stream; charset=utf-8; q=1", true},
		{"application/json;q=0.1, text/event-stream;q=0.9", true},
		{"text/event-stream;q=0, */*", false},
		{"text/event-stream;q=invalid", false},
		{"text/event-stream;q=NaN", false},
		{"text/event-stream;q=2", false},
		{"text/event-stream;q", false},
		{"text/*", false},
	} {
		req := httptest.NewRequest(http.MethodGet, "/graphql", nil)
		req.Header.Set("Accept", tc.accept)
		if got := transport.Match(req); got != tc.want {
			t.Errorf("Match(%q) = %v, want %v", tc.accept, got, tc.want)
		}
	}
}

func TestServeStreamsSubscriptionPayloads(t *testing.T) {
	executor := newStreamingExecutor()
	transport := New()

	body := strings.NewReader(`{"query":"subscription { userCreated { id } }"}`)
	req := sseRequest(http.MethodPost, "/graphql", body)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		transport.Serve(rec, req, executor)
		close(done)
	}()

	executor.source <- core.Response{Data: map[string]any{"userCreated": map[string]any{"id": "1"}}}
	executor.source <- core.Response{Data: map[string]any{"userCreated": map[string]any{"id": "2"}}}
	close(executor.source)
	<-done

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache, no-transform" {
		t.Fatalf("Cache-Control = %q", got)
	}

	events := readSSEEvents(t, rec.Body, 3)
	if events[0].Event != "next" {
		t.Fatalf("expected first event next, got %q", events[0].Event)
	}
	var first core.Response
	if err := json.Unmarshal([]byte(events[0].Data), &first); err != nil {
		t.Fatalf("decode first event: %v", err)
	}
	data := first.Data.(map[string]any)
	user := data["userCreated"].(map[string]any)
	if user["id"] != "1" {
		t.Fatalf("first id = %v", user["id"])
	}

	if events[2].Event != "complete" {
		t.Fatalf("expected complete event, got %q", events[2].Event)
	}
	if executor.gotReq.Query != "subscription { userCreated { id } }" {
		t.Fatalf("executor.Query = %q", executor.gotReq.Query)
	}
}

func TestServeSupportsGetWithQueryParameters(t *testing.T) {
	executor := newStreamingExecutor()
	transport := New()

	values := url.Values{
		"query":     {"subscription { userCreated { id } }"},
		"variables": {`{"limit":3}`},
	}
	req := sseRequest(http.MethodGet, "/graphql?"+values.Encode(), nil)
	rec := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		transport.Serve(rec, req, executor)
		close(done)
	}()

	executor.source <- core.Response{Data: map[string]any{"userCreated": map[string]any{"id": "1"}}}
	close(executor.source)
	<-done

	events := readSSEEvents(t, rec.Body, 2)
	if events[0].Event != "next" || events[1].Event != "complete" {
		t.Fatalf("unexpected events: %#v", events)
	}
	if executor.gotReq.Variables["limit"] != float64(3) {
		t.Fatalf("variables limit = %#v", executor.gotReq.Variables)
	}
}

func TestServeReturns400ForInvalidJSON(t *testing.T) {
	transport := New()
	req := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":`))
	rec := httptest.NewRecorder()

	transport.Serve(rec, req, &streamingExecutor{})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	var decoded core.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(decoded.Errors) != 1 {
		t.Fatalf("errors = %#v", decoded.Errors)
	}
}

func TestServeReturns400ForMissingQueryOnGet(t *testing.T) {
	transport := New()
	req := sseRequest(http.MethodGet, "/graphql", nil)
	rec := httptest.NewRecorder()

	transport.Serve(rec, req, &streamingExecutor{})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	var decoded core.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(decoded.Errors) != 1 || decoded.Errors[0].Message != "missing GraphQL query" {
		t.Fatalf("errors = %#v", decoded.Errors)
	}
}

func TestServeEnforcesMaxRequestBytesOnPost(t *testing.T) {
	transport := New(Config{MaxRequestBytes: 12})
	req := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
	rec := httptest.NewRecorder()

	transport.Serve(rec, req, &streamingExecutor{})

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestServeEnforcesMaxRequestBytesOnGet(t *testing.T) {
	transport := New(Config{MaxRequestBytes: 12})
	req := sseRequest(http.MethodGet, "/graphql?query=subscription%20%7Bx%7D", nil)
	rec := httptest.NewRecorder()

	transport.Serve(rec, req, &streamingExecutor{})

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestServeEnforcesMaxVariableBytes(t *testing.T) {
	transport := New(Config{MaxVariableBytes: 4})
	req := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }","variables":{"name":"too-long"}}`))
	rec := httptest.NewRecorder()

	transport.Serve(rec, req, &streamingExecutor{})

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if !strings.Contains(rec.Body.String(), "variables exceed") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestServeEmitsErrorAndCompleteOnSubscribeFailure(t *testing.T) {
	executor := &streamingExecutor{subErr: errors.New("subscribe failed")}
	transport := New()

	req := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
	rec := httptest.NewRecorder()
	transport.Serve(rec, req, executor)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	events := readSSEEvents(t, rec.Body, 2)
	if events[0].Event != "next" {
		t.Fatalf("expected next event, got %q", events[0].Event)
	}
	var res core.Response
	if err := json.Unmarshal([]byte(events[0].Data), &res); err != nil {
		t.Fatalf("decode event: %v", err)
	}
	if len(res.Errors) != 1 || res.Errors[0].Message != "subscribe failed" {
		t.Fatalf("errors = %#v", res.Errors)
	}
	if events[1].Event != "complete" {
		t.Fatalf("expected complete event, got %q", events[1].Event)
	}
}

func TestServeReturns500WhenStreamingUnsupported(t *testing.T) {
	transport := New()
	req := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
	w := &nonFlusherResponseWriter{header: make(http.Header)}

	transport.Serve(w, req, &streamingExecutor{})

	if w.status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.status, http.StatusInternalServerError)
	}
}

type failingStreamWriter struct {
	*httptest.ResponseRecorder
	writeErr        error
	failFlush       int
	writes, flushes int
}

func (w *failingStreamWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.failFlush != 0 {
		return w.ResponseRecorder.Write(p)
	}
	return len(p) - 1, w.writeErr
}

func (w *failingStreamWriter) FlushError() error {
	w.flushes++
	if w.flushes == w.failFlush {
		return io.ErrClosedPipe
	}
	return nil
}

func TestServeStopsAfterStreamFailure(t *testing.T) {
	for _, tc := range []struct {
		name                               string
		writeErr                           error
		failFlush, wantWrites, wantFlushes int
	}{
		{"write failure", io.ErrClosedPipe, 0, 1, 1},
		{"short write", nil, 0, 1, 1},
		{"header flush", nil, 1, 0, 1},
		{"event flush", nil, 2, 1, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &failingStreamWriter{ResponseRecorder: httptest.NewRecorder(), writeErr: tc.writeErr, failFlush: tc.failFlush}
			executor := &signalHoldExecutor{out: make(chan core.Response, 2), started: make(chan struct{})}
			executor.out <- core.Response{Data: "first"}
			executor.out <- core.Response{Data: "second"}
			close(executor.out)
			req := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
			New().Serve(w, req, executor)
			if w.writes != tc.wantWrites || w.flushes != tc.wantFlushes || len(executor.out) != 2-tc.wantWrites {
				t.Fatalf("writes=%d flushes=%d remaining=%d", w.writes, w.flushes, len(executor.out))
			}
			if tc.failFlush == 1 {
				if executor.ctx != nil {
					t.Fatal("subscribed after the initial flush failed")
				}
			} else if executor.ctx.Err() != context.Canceled {
				t.Fatal("subscription context still active after disconnect")
			}
		})
	}
}

type nonFlusherResponseWriter struct {
	header http.Header
	status int
	body   strings.Builder
}

func (w *nonFlusherResponseWriter) Header() http.Header         { return w.header }
func (w *nonFlusherResponseWriter) Write(b []byte) (int, error) { return w.body.Write(b) }
func (w *nonFlusherResponseWriter) WriteHeader(status int)      { w.status = status }

func TestSatisfiesCoreTransport(t *testing.T) {
	var _ core.Transport = New()
}

func TestServeEnforcesMaxActiveSubscriptions(t *testing.T) {
	started := make(chan struct{})
	out := make(chan core.Response)
	exec := &signalHoldExecutor{out: out, started: started}
	transport := New(Config{MaxActiveSubscriptions: 1})

	req1 := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { x }"}`))
	rec1 := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		transport.Serve(rec1, req1, exec)
	}()

	<-started

	req2 := sseRequest(http.MethodPost, "/graphql", strings.NewReader(`{"query":"subscription { y }"}`))
	rec2 := httptest.NewRecorder()
	transport.Serve(rec2, req2, newStreamingExecutor())

	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second stream status = %d, want 429", rec2.Code)
	}

	close(out)
	<-done
}

type signalHoldExecutor struct {
	ctx     context.Context
	out     chan core.Response
	started chan struct{}
}

func (signalHoldExecutor) Execute(context.Context, core.Request) core.Response {
	return core.Response{}
}

func (signalHoldExecutor) OperationKind(core.Request) (core.OperationKind, error) {
	return core.OperationSubscription, nil
}

func (e *signalHoldExecutor) Subscribe(ctx context.Context, _ core.Request) (<-chan core.Response, error) {
	e.ctx = ctx
	close(e.started)
	return e.out, nil
}

func TestReadRequestRejectsUnsupportedMethod(t *testing.T) {
	req := httptest.NewRequest(http.MethodPut, "/", nil)
	_, err := readRequest(req, Config{})
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected method error, got %v", err)
	}
}

func TestApplyServerLimitsCopiesUnsetValues(t *testing.T) {
	var nilTransport *Transport
	nilTransport.ApplyServerLimits(10, 20)

	transport := New(Config{MaxRequestBytes: 4})
	transport.ApplyServerLimits(10, 20)
	if transport.config.MaxRequestBytes != 4 {
		t.Fatalf("max request bytes = %d", transport.config.MaxRequestBytes)
	}
	if transport.config.MaxVariableBytes != 20 {
		t.Fatalf("max variable bytes = %d", transport.config.MaxVariableBytes)
	}
}

func TestLimitHelpersAndVariableBytesBranches(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/graphql", strings.NewReader("123456"))
	req.ContentLength = 6
	if err := limitPostSize(rec, req, 4); err == nil {
		t.Fatal("expected content length limit error")
	}

	req = httptest.NewRequest(http.MethodGet, "/graphql?query=12345", nil)
	if _, err := readRequest(req, Config{MaxRequestBytes: 4}); err == nil {
		t.Fatal("expected GET query size error")
	}

	if !requestBodyTooLarge(errors.New("request body too large")) {
		t.Fatal("expected max bytes reader error classification")
	}
	if !requestBodyTooLarge(errors.New("request exceeds 4 byte limit")) {
		t.Fatal("expected explicit byte limit classification")
	}
	if requestBodyTooLarge(errors.New("other")) {
		t.Fatal("unexpected body-too-large classification")
	}
	if requestBodyTooLarge(nil) {
		t.Fatal("nil error should not be too large")
	}

	if err := validateVariableBytes(map[string]any{"x": make(chan int)}, 10); err == nil {
		t.Fatal("expected variable marshal error")
	}
	if err := validateVariableBytes(map[string]any{"x": strings.Repeat("a", 20)}, 8); err == nil {
		t.Fatal("expected variable byte limit error")
	}
	if err := validateVariableBytes(map[string]any{"x": "ok"}, 0); err != nil {
		t.Fatalf("disabled variable byte limit: %v", err)
	}
}

func TestWriteEventKeepsEscapedNewlinesInOneFrame(t *testing.T) {
	rec := httptest.NewRecorder()
	if err := writeEvent(rec, "next", "first\r\nsecond"); err != nil {
		t.Fatal(err)
	}
	if got := rec.Body.String(); got != "event: next\ndata: \"first\\r\\nsecond\"\n\n" {
		t.Fatalf("unexpected frame %q", got)
	}
}

func TestWriteEventFallsBackOnMarshalError(t *testing.T) {
	unencodable := map[string]any{"x": make(chan int)}
	rec := httptest.NewRecorder()
	writeEvent(rec, "next", unencodable)
	body := rec.Body.String()
	if !strings.Contains(body, "failed to encode payload") {
		t.Fatalf("unexpected SSE body:\n%s", body)
	}
}

func TestWriteEventEmptyEventName(t *testing.T) {
	rec := httptest.NewRecorder()
	writeEvent(rec, "", map[string]string{"ping": "pong"})
	raw := strings.TrimSpace(rec.Body.String())
	if strings.Contains(raw, "event:") {
		t.Fatalf("empty event must omit event line\n%s", raw)
	}
	if !strings.Contains(raw, `"pong"`) {
		t.Fatalf("expected ping/pong payload\n%s", raw)
	}
}

func TestApplyServerLimitsBranches(t *testing.T) {
	var nilTransport *Transport
	nilTransport.ApplyServerLimits(1, 1) // nil receiver must be a no-op

	tr := &Transport{}
	tr.ApplyServerLimits(100, 200)
	if tr.config.MaxRequestBytes != 100 || tr.config.MaxVariableBytes != 200 {
		t.Fatalf("limits not applied: %+v", tr.config)
	}
	// Already-set limits must not be overwritten.
	tr.ApplyServerLimits(999, 999)
	if tr.config.MaxRequestBytes != 100 || tr.config.MaxVariableBytes != 200 {
		t.Fatalf("limits overwritten: %+v", tr.config)
	}
}

func TestLimitRequestSizeBranches(t *testing.T) {
	rec := httptest.NewRecorder()

	if err := limitPostSize(rec, httptest.NewRequest(http.MethodGet, "/?query=x", nil), 0); err != nil {
		t.Fatalf("disabled: %v", err)
	}

	big := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("x", 50)))
	if err := limitPostSize(rec, big, 10); err == nil {
		t.Fatal("expected POST over-limit error")
	}
	small := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("hi"))
	if err := limitPostSize(rec, small, 1024); err != nil {
		t.Fatalf("POST under limit: %v", err)
	}

	getBig := httptest.NewRequest(http.MethodGet, "/?query="+strings.Repeat("q", 50), nil)
	if _, err := readRequest(getBig, Config{MaxRequestBytes: 10}); err == nil {
		t.Fatal("expected GET over-limit error")
	}
	getSmall := httptest.NewRequest(http.MethodGet, "/?query=x", nil)
	if _, err := readRequest(getSmall, Config{MaxRequestBytes: 1024}); err != nil {
		t.Fatalf("GET under limit: %v", err)
	}
}

func TestValidateVariableBytesBranches(t *testing.T) {
	if err := validateVariableBytes(nil, 0); err != nil {
		t.Fatalf("disabled: %v", err)
	}
	if err := validateVariableBytes(map[string]any{"a": 1}, 1024); err != nil {
		t.Fatalf("under limit: %v", err)
	}
	if err := validateVariableBytes(map[string]any{"a": "looooooong"}, 4); err == nil {
		t.Fatal("expected over-limit error")
	}
	if err := validateVariableBytes(map[string]any{"bad": make(chan int)}, 1024); err == nil {
		t.Fatal("expected marshal error for unmarshalable variable")
	}
}

func TestRequestBodyTooLarge(t *testing.T) {
	if requestBodyTooLarge(nil) {
		t.Fatal("nil must be false")
	}
	if !requestBodyTooLarge(errors.New("http: request body too large")) {
		t.Fatal("expected true for body-too-large")
	}
	if !requestBodyTooLarge(errors.New("request exceeds 10 byte limit")) {
		t.Fatal("expected true for byte-limit message")
	}
	if requestBodyTooLarge(errors.New("some other error")) {
		t.Fatal("unrelated error must be false")
	}
}

func TestStreamQueryMatchesRequestDecoder(t *testing.T) {
	for _, raw := range []string{
		"query=subscription+%7Bx%7D&operationName=X&variables=%7B%7D&extensions=%7B%7D",
		"query=first&query=ignored", "%71uery=encoded", "query=hello%26world",
		"query=%zz&query=valid", "query=bad;value&query=valid", "extra=x&query=x",
		"query=x&variables=bad", "query=x&extensions=bad", "query=",
	} {
		r := sseRequest(http.MethodGet, "/?"+raw, nil)
		want, wantErr := core.DecodeGraphQLRequest(r)
		for _, limit := range []int64{0, 1024} {
			got, err := readRequest(r, Config{MaxRequestBytes: limit})
			if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(err, wantErr) {
				t.Errorf("%s limit %d: got %#v, %v, want %#v, %v", raw, limit, got, err, want, wantErr)
			}
		}
	}
}

func TestStreamBodyDecoding(t *testing.T) {
	const query = `{"query":"subscription{x}"}`
	for _, size := range []int64{int64(len(query)), -1, 5000} {
		r := sseRequest(http.MethodPost, "/", io.MultiReader(strings.NewReader(query[:3]), strings.NewReader(query[3:])))
		r.ContentLength = size
		if got, err := readRequest(r, Config{}); err != nil || got.Query != "subscription{x}" {
			t.Fatalf("size %d: %#v, %v", size, got, err)
		}
	}
	r := sseRequest(http.MethodPost, "/", strings.NewReader(query+" {}"))
	if got, err := readRequest(r, Config{}); err != nil || got.Query != "subscription{x}" {
		t.Fatalf("first value: %#v, %v", got, err)
	}
	r = sseRequest(http.MethodPost, "/", strings.NewReader(query))
	r.Body = http.MaxBytesReader(httptest.NewRecorder(), r.Body, 3)
	if _, err := readRequest(r, Config{}); !requestBodyTooLarge(err) {
		t.Fatalf("read error: %v", err)
	}
}

func BenchmarkStreamEvents(b *testing.B) {
	for _, tc := range []struct {
		name  string
		count int
	}{{"empty", 0}, {"one", 1}, {"many", 32}} {
		b.Run(tc.name, func(b *testing.B) {
			r := httptest.NewRequest(http.MethodGet, "/graphql?query=subscription%7Bx%7D", nil)
			t := New()
			b.ReportAllocs()
			for b.Loop() {
				e := &signalHoldExecutor{out: make(chan core.Response, tc.count), started: make(chan struct{})}
				for range tc.count {
					e.out <- core.Response{Data: "x"}
				}
				close(e.out)
				t.Serve(httptest.NewRecorder(), r, e)
			}
		})
	}
}
