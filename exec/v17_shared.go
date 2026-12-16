package exec

import (
	"cmp"
	"context"
	"slices"

	"github.com/grx-gql/grx/core"
	"github.com/grx-gql/grx/schema"
)

// A field requested by several sibling fragments is one resolver call.
// All participating scopes depend on the same work and its completion.
type v17Shared struct {
	owners  []int
	work    incrementalWork
	done    bool
	patch   core.PatchV17
	pending []core.PendingV17
	nested  []v17Group
	failure []core.Error
}

// Link shared work only after its parent survived null propagation.
type v17Part struct {
	scope *v17Scope
	sets  []*v17Shared
}

func (w *incrementalWork) share(set *v17Shared) *v17Scope {
	part, ok := w.itemVal.(*v17Part)
	if !ok {
		scope, _ := w.itemVal.(*v17Scope)
		if scope == nil {
			scope = &v17Scope{path: w.path, label: w.label}
		}
		part = &v17Part{scope: scope}
		w.itemVal = part
	}
	if len(set.work.selections) == 0 {
		part.sets = append(part.sets, set)
	}
	return part.scope
}

func (w *incrementalWork) deliveredScope() *v17Scope {
	switch part := w.itemVal.(type) {
	case *v17Scope:
		return part
	case *v17Part:
		part.scope.shared = append(part.scope.shared, part.sets...)
		return part.scope
	}
	return nil
}

func (p *v17Plan) shareFields() {
	work := p.arena.collector.work
	for i, index := range p.siblings {
		current := &work[index]
		var sets []*v17Shared
		for j := 0; j < len(current.selections); {
			field := current.selections[j]
			if !field.isField() {
				j++
				continue
			}
			var matches []int
			for _, other := range p.siblings[i+1:] {
				if fieldIndexV17(work[other].selections, field.responseKey()) >= 0 {
					if matches == nil {
						matches = []int{index, other}
					} else {
						matches = append(matches, other)
					}
				}
			}
			if len(matches) == 0 {
				j++
				continue
			}
			var shared *v17Shared
			for _, set := range sets {
				if slices.Equal(set.owners, matches) {
					shared = set
					break
				}
			}
			if shared == nil {
				shared = &v17Shared{work: *current, owners: matches}
				shared.work.itemVal = nil
				shared.work.selections = nil
				sets = append(sets, shared)
			}
			var children []v17Projection
			if len(field.Selections) > 0 {
				children = make([]v17Projection, 0, len(matches))
			}
			for _, owner := range matches {
				part := &work[owner]
				scope := part.share(shared)
				pos := fieldIndexV17(part.selections, field.responseKey())
				if len(field.Selections) > 0 {
					children = append(children, v17Projection{scope: scope, selections: part.selections[pos].Selections})
				}
				part.selections = append(part.selections[:pos:pos], part.selections[pos+1:]...)
			}
			if len(children) > 0 {
				field.Selections = p.arena.projections.common(children)
			}
			shared.work.selections = append(shared.work.selections, field)
		}
	}
}

// Register the child sets under an owned slice. Compute their intersection
// at the concrete object so type conditions and variables are respected.
func (p *v17Projections) common(children []v17Projection) []selection {
	selections := slices.Clone(children[0].selections)
	if p.firstCommon == nil {
		p.firstCommon = &selections[0]
		p.commonChildren = children
	} else {
		if p.shared == nil {
			p.shared = make(map[*selection][]v17Projection)
		}
		p.shared[&selections[0]] = children
	}
	return selections
}

func (e *Executor) commonV17Fields(arena *pathArena, object *schema.Object, children []v17Projection, fragments map[string]*fragmentDef) []selection {
	var common []selection
	for i, child := range children {
		fields, _, _ := e.prepareSelections(arena, object, child.selections, fragments)
		if i == 0 {
			common = slices.Clone(fields)
			continue
		}
		kept := common[:0]
		for _, field := range common {
			if fieldIndexV17(fields, field.responseKey()) >= 0 {
				kept = append(kept, field)
			}
		}
		common = kept
		if len(common) == 0 {
			return nil
		}
	}
	for i, field := range common {
		if len(field.Selections) == 0 {
			continue
		}
		nested := make([]v17Projection, len(children))
		for j, child := range children {
			fields, _, _ := e.prepareSelections(arena, object, child.selections, fragments)
			index := fieldIndexV17(fields, field.responseKey())
			nested[j] = v17Projection{scope: child.scope, selections: fields[index].Selections}
		}
		common[i].Selections = arena.projections.common(nested)
	}
	return common
}

// Resolve fields common to siblings once. Hold the result until the first
// successful owner publishes it. A failed sibling cannot consume its data.
func (e *Executor) prepareV17Peers(ctx context.Context, d *v17Delivery, scope *v17Scope) error {
	end := len(d.queue)
	changed := false
	for i := 0; i < len(scope.shared); i++ {
		shared := scope.shared[i]
		if shared.done {
			continue
		}
		changed = true
		shared.done = true
		work := shared.work
		payload := e.runIncrementalWork(ctx, work)
		if err := ctx.Err(); err != nil {
			return err
		}
		if payload.Data == nil || isNilPointer(payload.Data) {
			shared.failure = payload.Errors
			continue
		}
		shared.patch = core.PatchV17{Data: payload.Data, Errors: payload.Errors}
		if len(d.arena.collector.work) > 0 {
			// Do not run nested work until a successful owner announces it.
			mark := len(d.queue)
			shared.pending = d.announce(work.path, payload.Data)
			if len(d.queue) > mark {
				shared.nested = slices.Clone(d.queue[mark:])
				clear(d.queue[mark:])
				d.queue = d.queue[:mark]
				d.held = append(d.held, shared)
			}
			d.arena.collector.work = nil
		}
	}
	if !changed {
		return nil
	}
	// Complete ready siblings first, followed by direct fields, then any child
	// work just discovered. Keep independent streams in their original order.
	n := 1
	for n < end && !d.queue[n].work.stream && slices.Equal(scope.path, d.queue[n].basePath()) {
		n++
	}
	if n > 1 {
		slices.SortStableFunc(d.queue[:n], func(a, b v17Group) int { return cmp.Compare(a.stage(), b.stage()) })
	}
	return nil
}

func (g *v17Group) basePath() []any {
	if g.scope != nil {
		return g.scope.path
	}
	return g.work.path
}

func (g *v17Group) stage() int {
	if g.scope == nil || len(g.scope.shared) == 0 {
		return 1
	}
	for _, s := range g.scope.shared {
		if !s.done {
			return 1
		}
	}
	for _, part := range g.scope.extra {
		if len(part.selections) > 0 {
			return 2
		}
	}
	if len(g.work.selections) > 0 {
		return 1
	}
	return 0
}
