package exec

import (
	"reflect"
	"testing"
)

func TestPathArenaReleasesRequestState(t *testing.T) {
	a := &pathArena{
		batch:          newBatchExecution(),
		collector:      &incrementalCollector{work: []incrementalWork{{source: "pending"}}},
		resolverCache:  map[resolverKey]resolverCacheEntry{{source: "user"}: {value: "cached"}},
		parallelCache:  &parallelResolverCache{},
		apollo:         newApolloTrace(),
		selectionPlans: selectionPlanCache{key: selectionPlanKey{first: &selection{Name: "user"}}},
	}
	root := extendAppendedPath(a, nil, "user")
	deep := extendAppendedPath(a, root, "name")
	extendAppendedPath(a, nil, "other")
	a.reset()
	if !reflect.DeepEqual(*a, pathArena{buf: deep[:0]}) {
		t.Error("arena retained request state")
	}
	for i, segment := range deep {
		if segment != nil {
			t.Errorf("path slot %d retained %v", i, segment)
		}
	}
	next := extendAppendedPath(a, nil, "next")
	if len(next) != 1 || next[0] != "next" || &next[0] != &root[0] {
		t.Fatal("expected reuse of the cleared path buffer")
	}
}
