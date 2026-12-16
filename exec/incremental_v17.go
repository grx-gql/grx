package exec

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"

	"github.com/grx-gql/grx/core"
)

// ExecuteIncrementalV17 streams the GraphQL.js 17.0.0 incremental format.
// Each callback finishes before the next unit of work begins.
func (e *Executor) ExecuteIncrementalV17(ctx context.Context, req core.Request, initial func(core.InitialV17) error, subsequent func(core.SubsequentV17) error) error {
	delivery := v17Delivery{initial: initial, subsequent: subsequent}
	return e.executeIncrementalStream(ctx, req, func(r core.Response) error { return initial(initialV17(r, nil)) }, nil, &delivery)
}

type v17Delivery struct {
	initial    func(core.InitialV17) error
	subsequent func(core.SubsequentV17) error
	nextID     int
	queue      []v17Group
}

type v17Group struct {
	id     string
	work   incrementalWork
	parent any
}

func initialV17(r core.Response, pending []core.PendingV17) core.InitialV17 {
	data := r.Data
	if r.DataNull {
		data = json.RawMessage("null")
	}
	return core.InitialV17{Data: data, Errors: r.Errors, Extensions: r.Extensions, Pending: pending, HasNext: len(pending) > 0}
}

// A producer can enqueue itself after completing one item. Nested groups
// are announced separately, while the continuation keeps its original ID.
type streamSource interface {
	advance(context.Context, *Executor, *incrementalCollector, incrementalWork) core.IncrementalPayload
	release()
}

type sliceStream struct {
	raw   reflect.Value
	index int
}

func (s *sliceStream) release() { s.raw = reflect.Value{} }

func (s *sliceStream) advance(ctx context.Context, e *Executor, c *incrementalCollector, w incrementalWork) core.IncrementalPayload {
	w.itemVal = s.raw.Index(s.index).Interface()
	payload := e.runIncrementalWork(ctx, w)
	s.index++
	if !payload.ItemsNull && s.index < s.raw.Len() {
		w.itemVal = s
		w.path = appendPath(w.path[:len(w.path)-1], s.index)
		c.work = append(c.work, w)
	}
	return payload
}

func releaseStream(w incrementalWork) {
	if source, ok := w.itemVal.(streamSource); ok {
		source.release()
	}
}

func (d *v17Delivery) release() {
	for _, group := range d.queue {
		releaseStream(group.work)
	}
}

func (d *v17Delivery) announce(work []incrementalWork, base []any, data any) []core.PendingV17 {
	var pending []core.PendingV17
	for _, w := range work {
		path := w.path
		if w.stream {
			path = path[:len(path)-1]
		}
		if !incrementalPathContains(base, path) {
			releaseStream(w)
			continue
		}
		parent := deliveredValue(data, path[len(base):])
		if parent == nil || isNilPointer(parent) {
			releaseStream(w)
			continue
		}
		id := strconv.Itoa(d.nextID)
		d.nextID++
		if path == nil {
			path = []any{}
		}
		pending = append(pending, core.PendingV17{ID: id, Path: path, Label: w.label})
		d.queue = append(d.queue, v17Group{id: id, work: w, parent: parent})
	}
	return pending
}

func deliveredValue(value any, path []any) any {
	for _, part := range path {
		switch source := value.(type) {
		case *core.OrderedObject:
			if source == nil {
				return nil
			}
			value = nil
			for _, field := range source.Fields() {
				if field.Name == part {
					value = field.Value
					break
				}
			}
		case []any:
			index, ok := part.(int)
			if !ok || index < 0 || index >= len(source) {
				return nil
			}
			value = source[index]
		case []*core.OrderedObject:
			index, ok := part.(int)
			if !ok || index < 0 || index >= len(source) {
				return nil
			}
			value = source[index]
		default:
			return nil
		}
	}
	return value
}

// A deferred selection may continue an object already present in an earlier
// result. Route its additional fields relative to that object's location.
func deferredPatches(out []core.PatchV17, id string, parent any, data *core.OrderedObject, path []any) []core.PatchV17 {
	var direct *core.OrderedObject
	start := len(out)
	for i, field := range data.Fields() {
		child, ok := field.Value.(*core.OrderedObject)
		if ok && child != nil {
			existing, _ := deliveredValue(parent, []any{field.Name}).(*core.OrderedObject)
			if existing != nil {
				if direct == nil {
					direct = core.NewOrderedObject(len(data.Fields()))
					for _, f := range data.Fields()[:i] {
						direct.Set(f.Name, f.Value)
					}
				}
				out = deferredPatches(out, id, existing, child, appendPath(path, field.Name))
				continue
			}
		}
		if direct != nil {
			direct.Set(field.Name, field.Value)
		}
	}
	if direct == nil {
		direct = data
	}
	if len(direct.Fields()) > 0 || len(out) == start {
		out = append(out, core.PatchV17{ID: id, SubPath: path, Data: direct})
	}
	return out
}

func (e *Executor) deliverV17(ctx context.Context, collector *incrementalCollector, r core.Response, d *v17Delivery) error {
	defer d.release()
	var pending []core.PendingV17
	if r.HasNext != nil && *r.HasNext && !r.DataNull {
		pending = d.announce(collector.work, nil, r.Data)
	} else {
		for _, w := range collector.work {
			releaseStream(w)
		}
	}
	collector.work = nil
	if err := d.initial(initialV17(r, pending)); err != nil {
		return err
	}
	for len(d.queue) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		group := &d.queue[0]
		work := group.work
		continued := false
		var payload core.IncrementalPayload
		if src, ok := work.itemVal.(streamSource); ok {
			payload = src.advance(ctx, e, collector, work)
			if n := len(collector.work); n > 0 && collector.work[n-1].itemVal == src {
				group.work = collector.work[n-1]
				collector.work[n-1] = incrementalWork{}
				collector.work = collector.work[:n-1]
				continued = true
			}
		} else {
			payload = e.runIncrementalWork(ctx, work)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var frame core.SubsequentV17
		var fatal []core.Error
		var data any
		switch {
		case payload.ItemsNull || !work.stream && (payload.Data == nil || isNilPointer(payload.Data)):
			fatal = payload.Errors
			continued = false
		case work.stream && len(payload.Items) == 0:
		// The producer ended after its final item was sent.
		case work.stream:
			data = payload.Items[0]
			frame.Incremental = []core.PatchV17{{ID: group.id, Items: payload.Items, Errors: payload.Errors}}
		default:
			data = payload.Data
			frame.Incremental = deferredPatches(nil, group.id, group.parent, data.(*core.OrderedObject), nil)
			frame.Incremental[0].Errors = payload.Errors
		}
		if !continued {
			frame.Completed = []core.CompletedV17{{ID: group.id, Errors: fatal}}
			d.queue[0] = v17Group{}
			d.queue = d.queue[1:]
		}
		if len(collector.work) > 0 {
			frame.Pending = d.announce(collector.work, work.path, data)
			collector.work = nil
		}
		frame.HasNext = len(d.queue) > 0
		if err := d.subsequent(frame); err != nil {
			return err
		}
	}
	return ctx.Err()
}
