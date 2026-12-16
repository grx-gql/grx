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
	held       []*v17Shared
	arena      *pathArena
	initial    func(core.InitialV17) error
	subsequent func(core.SubsequentV17) error
	nextID     int
	queue      []v17Group
}

type v17Group struct {
	id    string
	work  *incrementalWork
	scope *v17Scope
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

// Slices have a known end. Keep the cursor on its group without enqueuing
// another work item. Child work still needs the current item's original path.
func (s *sliceStream) next(ctx context.Context, e *Executor, c *incrementalCollector, group *v17Group) (core.IncrementalPayload, bool) {
	w := *group.work
	w.itemVal = s.raw.Index(s.index).Interface()
	payload := e.runIncrementalWork(ctx, w)
	s.index++
	if payload.ItemsNull || s.index == s.raw.Len() {
		return payload, false
	}
	last := len(w.path) - 1
	if len(c.work) == 0 {
		group.work.path[last] = s.index
	} else {
		group.work.path = appendPath(w.path[:last], s.index)
	}
	return payload, true
}

func releaseStream(w incrementalWork) {
	if source, ok := w.itemVal.(streamSource); ok {
		source.release()
	}
}

func (d *v17Delivery) pop() {
	*d.queue[0].work = incrementalWork{}
	d.queue[0] = v17Group{}
	d.queue = d.queue[1:]
}

func (d *v17Delivery) release() {
	for _, shared := range d.held {
		for _, g := range shared.nested {
			releaseStream(*g.work)
		}
	}
	for _, group := range d.queue {
		releaseStream(*group.work)
	}
}

func (d *v17Delivery) announce(base []any, data any) []core.PendingV17 {
	arena := d.arena
	var pending []core.PendingV17
	for index := range arena.collector.work {
		w := &arena.collector.work[index]
		path := w.path
		if w.stream {
			path = path[: len(path)-1 : len(path)-1]
			if arena.projections.active() {
				w.selections = arena.projections.streamSelections(w.selections)
			}
		} else if w.object == nil {
			continue
		}
		if !incrementalPathContains(base, path) {
			releaseStream(*w)
			continue
		}
		parent := deliveredValue(data, path[len(base):])
		if parent == nil || isNilPointer(parent) {
			releaseStream(*w)
			continue
		}
		var scope *v17Scope
		if !w.stream {
			scope = w.deliveredScope()
		}
		if scope != nil {
			if scope.id != "" {
				scope.extra = append(scope.extra, w)
				continue
			}
			path = scope.path
		}
		id := strconv.Itoa(d.nextID)
		d.nextID++
		if scope != nil {
			scope.id = id
		}
		if path == nil {
			path = []any{}
		}
		pending = append(pending, core.PendingV17{ID: id, Path: path, Label: w.label})
		d.queue = append(d.queue, v17Group{id: id, work: w, scope: scope})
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

func (e *Executor) deliverV17(ctx context.Context, collector *incrementalCollector, r core.Response, d *v17Delivery) error {
	defer d.release()
	var pending []core.PendingV17
	if r.HasNext != nil && *r.HasNext && !r.DataNull {
		pending = d.announce(nil, r.Data)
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
		if group.scope != nil && len(group.scope.shared) > 0 {
			current := group.scope
			if err := e.prepareV17Peers(ctx, d, current); err != nil {
				return err
			}
			group = &d.queue[0]
			if group.scope != current {
				continue
			}
		}
		work := *group.work
		if group.scope != nil && (len(group.scope.extra) > 0 || len(group.scope.shared) > 0) {
			frame, err := e.completeV17Group(ctx, d, group)
			if err != nil {
				return err
			}
			d.pop()
			frame.HasNext = len(d.queue) > 0
			if err := d.subsequent(frame); err != nil {
				return err
			}
			continue
		}
		continued := false
		var payload core.IncrementalPayload
		switch src := work.itemVal.(type) {
		case *sliceStream:
			payload, continued = src.next(ctx, e, collector, group)
		case streamSource:
			payload = src.advance(ctx, e, collector, work)
			if n := len(collector.work); n > 0 && collector.work[n-1].itemVal == src {
				*group.work = collector.work[n-1]
				collector.work[n-1] = incrementalWork{}
				collector.work = collector.work[:n-1]
				continued = true
			}
		default:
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
			var subPath []any
			if group.scope != nil {
				subPath = work.path[len(group.scope.path):]
			}
			frame.Incremental = []core.PatchV17{{ID: group.id, SubPath: subPath, Data: data, Errors: payload.Errors}}
		}
		if !continued {
			frame.Completed = []core.CompletedV17{{ID: group.id, Errors: fatal}}
			d.pop()
		}
		if len(collector.work) > 0 {
			frame.Pending = d.announce(work.path, data)
			collector.work = nil
		}
		frame.HasNext = len(d.queue) > 0
		if err := d.subsequent(frame); err != nil {
			return err
		}
	}
	return ctx.Err()
}

// A deferred fragment completes atomically. A required child failure invalidates
// its entire patch set, including nested streams that have not been announced.
func (e *Executor) completeV17Group(ctx context.Context, d *v17Delivery, group *v17Group) (core.SubsequentV17, error) {
	scope := group.scope
	count := len(scope.extra)
	if len(group.work.selections) > 0 {
		count++
	}
	for _, shared := range scope.shared {
		if shared.patch.Data != nil {
			count++
		}
	}
	frame := core.SubsequentV17{Completed: []core.CompletedV17{{ID: group.id}}, Incremental: make([]core.PatchV17, 0, count)}
	start := len(d.queue)
	for _, shared := range scope.shared {
		if len(shared.failure) > 0 {
			return d.failedGroup(start, group.id, shared.failure), nil
		}
		if shared.patch.Data == nil {
			continue
		}
		patch := shared.patch
		patch.ID = group.id
		patch.SubPath = shared.work.path[len(scope.path):]
		frame.Incremental = append(frame.Incremental, patch)
		frame.Pending = append(frame.Pending, shared.pending...)
	}
	first := group.work
	// Fields continuing earlier objects precede fields at the fragment root.
	rootLast := len(scope.shared) == 0 && len(first.path) == len(scope.path)
	for i := 0; i <= len(scope.extra); i++ {
		work := first
		if rootLast && i < len(scope.extra) {
			work = scope.extra[i]
		} else if !rootLast && i > 0 {
			work = scope.extra[i-1]
		}
		if len(work.selections) == 0 {
			continue
		}
		failure, err := e.resolveV17Part(ctx, d, group, &frame, work)
		if err != nil {
			return core.SubsequentV17{}, err
		}
		if len(failure) > 0 {
			return d.failedGroup(start, group.id, failure), nil
		}
	}
	for _, shared := range scope.shared {
		shared.patch = core.PatchV17{}
		shared.pending = nil
		d.queue = append(d.queue, shared.nested...)
		shared.nested = nil
	}
	return frame, nil
}

func (d *v17Delivery) failedGroup(start int, id string, errs []core.Error) core.SubsequentV17 {
	for _, nested := range d.queue[start:] {
		releaseStream(*nested.work)
	}
	clear(d.queue[start:])
	d.queue = d.queue[:start]
	return core.SubsequentV17{Completed: []core.CompletedV17{{ID: id, Errors: errs}}}
}

func (e *Executor) resolveV17Part(ctx context.Context, d *v17Delivery, group *v17Group, frame *core.SubsequentV17, work *incrementalWork) ([]core.Error, error) {
	payload := e.runIncrementalWork(ctx, *work)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if payload.Data == nil || isNilPointer(payload.Data) {
		return payload.Errors, nil
	}
	if len(payload.Data.(*core.OrderedObject).Fields()) != 0 || len(payload.Errors) != 0 {
		frame.Incremental = append(frame.Incremental, core.PatchV17{ID: group.id, SubPath: work.path[len(group.scope.path):], Data: payload.Data, Errors: payload.Errors})
	}
	if len(d.arena.collector.work) > 0 {
		frame.Pending = append(frame.Pending, d.announce(work.path, payload.Data)...)
		d.arena.collector.work = nil
	}
	return nil, nil
}
