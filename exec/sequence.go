package exec

import (
	"context"
	"fmt"
	"iter"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

// A cursor occupies a single queue entry irrespective of the producer length.
type sequenceCursor struct {
	next func() (any, error, bool)
	stop func()
}

func (c *sequenceCursor) pull() (value any, err error, ok bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic during list iteration: %v", recovered)
			ok = true
		}
	}()
	return c.next()
}

func (e *Executor) sequenceItem(ctx context.Context, work incrementalWork, value any, err error) (any, []core.Error) {
	if err != nil {
		e.notifyError(ctx, err)
		return nil, []core.Error{newFieldError(e.maskError(err, true).Error(), work.path, core.Location{})}
	}
	if len(e.loaders) > 0 {
		arena := lookupPathArena(ctx)
		parent := arena.batch
		defer func() { arena.batch = parent }()
		return e.completeBatchValue(ctx, work.itemType, value, work.selections, work.fragments, work.path)
	}
	return e.completeValue(ctx, work.itemType, value, work.selections, work.fragments, work.path)
}

func (e *Executor) completeSequence(ctx context.Context, source schema.ListSource, work incrementalWork, count int, collector *incrementalCollector) ([]any, []core.Error) {
	seq := source.Items()
	if seq == nil {
		return nil, nil
	}
	next, stop := iter.Pull2(seq)
	cursor := &sequenceCursor{next: next, stop: stop}
	queued := false
	defer func() {
		if !queued {
			stop()
		}
	}()
	items := make([]any, 0)
	var errs []core.Error
	path := work.path
	arena := lookupPathArena(ctx)
	mark := 0
	if collector != nil {
		mark = len(collector.work)
	}
	for collector == nil || len(items) < count {
		if err := ctx.Err(); err != nil {
			return nil, append(errs, newFieldError(err.Error(), path, core.Location{}))
		}
		value, err, ok := cursor.pull()
		if !ok {
			return items, errs
		}
		work.path = extendAppendedPath(arena, path, len(items))
		item, failures := e.sequenceItem(ctx, work, value, err)
		errs = append(errs, failures...)
		if item == nil && !isNullableGraphQLType(work.itemType) {
			if collector != nil {
				abandoned := incrementalCollector{work: collector.work[mark:]}
				abandoned.stopSequences()
				clear(collector.work[mark:])
				collector.work = collector.work[:mark]
			}
			return nil, errs
		}
		items = append(items, item)
	}
	work.path = appendPath(path, len(items))
	work.itemVal = cursor
	work.stream = true
	work.loaderContext = ctx
	collector.work = append(collector.work, work)
	queued = true
	return items, errs
}

func (cursor *sequenceCursor) release() { cursor.stop() }

func (cursor *sequenceCursor) advance(ctx context.Context, e *Executor, collector *incrementalCollector, work incrementalWork) core.IncrementalPayload {
	queued := false
	defer func() {
		if !queued {
			cursor.release()
		}
	}()
	value, err, ok := cursor.pull()
	if !ok {
		return core.IncrementalPayload{Items: []any{}}
	}
	if len(e.loaders) > 0 {
		ctx = work.loaderContext
	}
	item, failures := e.sequenceItem(ctx, work, value, err)
	patch := core.IncrementalPayload{Path: work.path, Label: work.label, Items: []any{item}, Errors: failures}
	if item == nil && !isNullableGraphQLType(work.itemType) {
		patch.Items = nil
		patch.ItemsNull = true
		collector.work = incrementalWorkOutsidePath(collector.work, work.path[:len(work.path)-1])
		return patch
	}
	last := len(work.path) - 1
	work.path = appendPath(work.path[:last], work.path[last].(int)+1)
	collector.work = append(collector.work, work)
	queued = true
	return patch
}

func (c *incrementalCollector) stopSequences() {
	for _, work := range c.work {
		if cursor, ok := work.itemVal.(*sequenceCursor); ok {
			cursor.release()
		}
	}
}
