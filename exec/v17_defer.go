package exec

import (
	"context"
	"slices"

	"github.com/grx-gql/grx/schema"
)

// One fragment may produce patches at several paths, all sharing the ID
// announced at the original parent. Only delivered parents count.
type v17Scope struct {
	shared []*v17Shared
	slot   int
	path   []any
	label  string
	id     string
	extra  []*incrementalWork
}

type v17Projection struct {
	scope      *v17Scope
	selections []selection
}

// The key is the first selection of an owned child slice. Reuse the same
// projection across every item, keeping a single shared field inline.
type v17Projections struct {
	firstCommon    *selection
	commonChildren []v17Projection
	commonObject   *schema.Object
	commonFields   []selection
	shared         map[*selection][]v17Projection
	first          *selection
	inline         [1]v17Projection
	other          map[*selection][]v17Projection
}

func (p *v17Projections) active() bool {
	return p.first != nil || p.other != nil || p.firstCommon != nil
}

func (p *v17Projections) reset() {
	if p.active() {
		*p = v17Projections{}
	}
}

func (p *v17Projections) get(selections []selection) []v17Projection {
	if len(selections) == 0 {
		return nil
	}
	key := &selections[0]
	if key == p.first {
		return p.inline[:]
	}
	if p.firstCommon == key {
		return p.commonChildren
	}
	if p.shared != nil {
		if peers := p.shared[key]; peers != nil {
			return peers
		}
	}
	return p.other[key]
}

func (p *v17Projections) add(key *selection, projection v17Projection) {
	if !p.active() {
		p.first = key
		p.inline[0] = projection
		return
	}
	if p.other == nil {
		p.other = make(map[*selection][]v17Projection)
	}
	if key == p.first {
		p.other[key] = append(p.other[key], p.inline[0])
		p.first = nil
	}
	p.other[key] = append(p.other[key], projection)
}

type v17Plan struct {
	siblings  []int
	arena     *pathArena
	object    *schema.Object
	source    any
	path      []any
	fragments map[string]*fragmentDef
	fields    []selection
	owned     []selection
}

func fieldIndexV17(fields []selection, key string) int {
	for i := range fields {
		if fields[i].responseKey() == key {
			return i
		}
	}
	return -1
}

// Split at response keys that were already requested. Scheduling additional
// selections on the child preserves its source, concrete type and list index.
func (p *v17Plan) project(index int, group *v17Scope, selections []selection) {
	if p.owned == nil {
		p.owned = slices.Clone(p.fields)
	}
	child := &p.owned[index]
	if &child.Selections[0] == &p.fields[index].Selections[0] {
		child.Selections = slices.Clone(child.Selections)
	}
	p.arena.projections.add(&child.Selections[0], v17Projection{scope: group, selections: selections})
}

func (e *Executor) planV17Defers(ctx context.Context, p v17Plan, selections []selection, defers []pendingDefer) []selection {
	inherited := p.arena.projections.get(selections)
	if n := len(inherited) + len(defers); n > 1 {
		p.siblings = make([]int, 0, n)
	}
	for _, d := range defers {
		e.scheduleV17(ctx, &p, d, nil)
	}
	for _, child := range inherited {
		e.scheduleV17(ctx, &p, pendingDefer{label: child.scope.label, selections: child.selections}, child.scope)
	}
	if len(p.siblings) > 1 {
		p.shareFields()
	}
	if p.owned != nil {
		return p.owned
	}
	return p.fields
}

func (e *Executor) scheduleV17(ctx context.Context, p *v17Plan, d pendingDefer, scope *v17Scope) {
	deferred, nested, errs := e.prepareSelections(p.arena, p.object, d.selections, p.fragments)
	if len(errs) > 0 {
		// Preserve directive errors on the deferred frame.
		p.enqueue(ctx, d.selections, d.label, scope)
		return
	}
	origin := scope == nil
	var direct []selection
	shared := false
	projected := false
	for j := range deferred {
		field := &deferred[j]
		index := fieldIndexV17(p.fields, field.responseKey())
		if index < 0 {
			if shared {
				direct = append(direct, *field)
			}
			continue
		}
		if !shared {
			direct = slices.Clone(deferred[:j])
			shared = true
		}
		if len(field.Selections) == 0 || len(p.fields[index].Selections) == 0 {
			continue
		}
		key := &p.fields[index].Selections[0]
		if pr := &p.arena.projections; pr.firstCommon != nil && (key == pr.firstCommon || pr.shared[key] != nil) {
			continue
		}
		if scope == nil {
			scope = &v17Scope{path: clonePath(p.path), label: d.label}
		}
		p.project(index, scope, field.Selections)
		projected = true
	}
	if !shared {
		direct = deferred
	}
	if len(nested) > 0 {
		if len(direct) == 0 && !projected {
			for _, inner := range nested {
				e.scheduleV17(ctx, p, inner, nil)
			}
			return
		}
		direct = direct[:len(direct):len(direct)]
		for _, inner := range nested {
			remaining := e.remainingV17(p, inner.selections, direct)
			if len(remaining) == 0 {
				continue
			}
			direct = append(direct, selection{Selections: remaining, Directives: []directive{{Name: "defer", Args: map[string]any{"label": inner.label}}}})
		}
	}
	if len(direct) > 0 {
		p.enqueue(ctx, direct, d.label, scope)
	} else if origin && projected {
		// Reserve document order before siblings enqueue work. A null parent
		// or a completely redundant fragment leaves this slot empty.
		c := p.arena.collector
		c.work = append(c.work, incrementalWork{})
		scope.slot = len(c.work)
	}
}

// Nested fragments can repeat leaves delivered in an earlier frame.
func (e *Executor) remainingV17(p *v17Plan, selections, additional []selection) []selection {
	fields, nested, errs := e.prepareSelections(p.arena, p.object, selections, p.fragments)
	if len(errs) != 0 || len(nested) != 0 {
		return selections
	}
	var out []selection
	for i := range fields {
		field := &fields[i]
		if len(field.Selections) == 0 && (fieldIndexV17(p.fields, field.responseKey()) >= 0 || fieldIndexV17(additional, field.responseKey()) >= 0) {
			if out == nil {
				out = make([]selection, i, len(fields)-1)
				copy(out, fields[:i])
			}
		} else if out != nil {
			out = append(out, *field)
		}
	}
	if out == nil {
		return fields
	}
	return out
}

func (p *v17Plan) enqueue(ctx context.Context, selections []selection, label string, scope *v17Scope) {
	c := p.arena.collector
	work := deferredWork(ctx, p.object, p.source, selections, p.fragments, clonePath(p.path), label)
	if scope != nil {
		work.itemVal = scope
		if scope.slot != 0 {
			if p.siblings != nil {
				p.siblings = append(p.siblings, scope.slot-1)
			}
			c.work[scope.slot-1] = work
			scope.slot = 0
			return
		}
	}
	if p.siblings != nil {
		if len(p.siblings) == 0 {
			c.work = slices.Grow(c.work, cap(p.siblings))
		}
		p.siblings = append(p.siblings, len(c.work))
	}
	c.work = append(c.work, work)
}

// A streamed tail has no prior object to patch. Select its extra fields in
// the item itself and keep any explicit nested directives intact.
func (p *v17Projections) streamSelections(selections []selection) []selection {
	extra := p.get(selections)
	if len(extra) == 0 {
		return selections
	}
	out := selections[:len(selections):len(selections)]
	for _, child := range extra {
		out = append(out, child.selections...)
	}
	return out
}
