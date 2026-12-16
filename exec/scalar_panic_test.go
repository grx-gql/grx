package exec

import (
	"reflect"
	"strings"
	"testing"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/plugins"
	"github.com/grx-gql/grx/schema"
)

type eventDate struct{ text string }
type datedEvent struct {
	Name string
	When *eventDate
}
type datedSubscription struct{}

func (datedSubscription) Tick() <-chan datedEvent {
	events := make(chan datedEvent, 2)
	events <- datedEvent{Name: "first", When: &eventDate{}}
	events <- datedEvent{Name: "second", When: &eventDate{text: "valid"}}
	close(events)
	return events
}

func dateSchema(t testing.TB) *schema.Schema {
	t.Helper()
	s, err := schema.Build(schema.Config{Query: testQuery{}, Subscription: datedSubscription{}, Scalars: []schema.ScalarConfig{{
		Name: "Date", Type: eventDate{}, Parse: func(v any) (any, error) { return v, nil },
		Serialize: func(v any) (any, error) {
			text := v.(*eventDate).text
			if text == "" {
				panic("missing date")
			}
			return text, nil
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSubscriptionScalarPanic(t *testing.T) {
	hook := &incrementalResponseHook{}
	e := New(dateSchema(t), []plugins.Plugin{hook}, WithClientErrorMasking("masked"))
	stream, err := e.Subscribe(t.Context(), core.Request{Query: "subscription { updates: tick { name at: when } }"})
	if err != nil {
		t.Fatal(err)
	}
	first := <-stream
	if len(first.Errors) != 1 || first.Errors[0].Message != "masked" || !reflect.DeepEqual(first.Errors[0].Path, []any{"updates", "at"}) || len(first.Errors[0].Locations) != 1 {
		t.Fatalf("first event errors: %#v", first.Errors)
	}
	event := responseObject(t, responseObject(t, first.Data)["updates"])
	if value, ok := event["at"]; !ok || value != nil || event["name"] != "first" {
		t.Fatalf("partial event: %#v", event)
	}
	second := <-stream
	event = responseObject(t, responseObject(t, second.Data)["updates"])
	if len(second.Errors) != 0 || event["at"] != "valid" || event["name"] != "second" {
		t.Fatalf("next event: %#v, errors: %v", event, second.Errors)
	}
	if _, ok := <-stream; ok {
		t.Fatal("unexpected extra event")
	}
	if hook.observed == nil || !strings.Contains(hook.observed.Error(), "missing date") {
		t.Fatalf("plugin error: %v", hook.observed)
	}
}

func TestScalarPanicNonNullList(t *testing.T) {
	s := dateSchema(t)
	e := New(s, nil)
	dates := &schema.List{OfType: &schema.NonNull{OfType: s.Types["Date"]}}
	result, errs := e.completeValue(t.Context(), dates, []*eventDate{{text: "valid"}, {}}, nil, nil, []any{"dates"})
	if result != nil || len(errs) != 1 || !reflect.DeepEqual(errs[0].Path, []any{"dates", 1}) || !strings.Contains(errs[0].Message, "missing date") {
		t.Fatalf("list result: %#v, errors: %#v", result, errs)
	}
}

func BenchmarkScalarCompletion(b *testing.B) {
	s := dateSchema(b)
	e := New(s, nil)
	for _, tc := range []struct {
		name  string
		value any
	}{{"String", "text"}, {"Date", &eventDate{text: "valid"}}} {
		b.Run(tc.name, func(b *testing.B) {
			scalar := s.Types[tc.name]
			if scalar == nil {
				b.Fatalf("missing scalar %s", tc.name)
			}
			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				if _, errs := e.completeValue(ctx, scalar, tc.value, nil, nil, nil); len(errs) != 0 {
					b.Fatal(errs)
				}
			}
		})
	}
}
