package websocket

import (
	"strconv"
	"testing"
)

func TestDispatcherCancelAllDetachesOperations(t *testing.T) {
	d := newDispatcher(nil, nil, Config{})
	canceled := make(map[string]int)
	ids := []string{"a", "b", "c"}
	for _, id := range ids {
		d.subscriptions[id] = &activeSubscription{cancel: func() {
			if !d.mu.TryLock() {
				t.Fatal("cancellation ran under the registry lock")
			}
			defer d.mu.Unlock()
			if len(d.subscriptions) != 0 {
				t.Fatal("operations were still visible during cancellation")
			}
			canceled[id]++
		}}
	}
	d.cancelAll()
	d.cancelAll()
	for _, id := range ids {
		if canceled[id] != 1 {
			t.Fatalf("canceled %q %d times", id, canceled[id])
		}
	}
}

func pendingOperations(count int) map[string]*activeSubscription {
	pending := make(map[string]*activeSubscription, count)
	for i := range count {
		pending[strconv.Itoa(i)] = &activeSubscription{cancel: func() {}}
	}
	return pending
}

func TestDispatcherCancelAllAllocations(t *testing.T) {
	d := newDispatcher(nil, nil, Config{})
	for _, count := range []int{0, 1, 64} {
		pending := pendingOperations(count)
		allocations := testing.AllocsPerRun(100, func() {
			d.subscriptions = pending
			d.cancelAll()
		})
		if allocations != 0 {
			t.Errorf("%d operations: %.0f allocations during session cleanup", count, allocations)
		}
	}
}

func BenchmarkDispatcherCancelAll(b *testing.B) {
	for _, count := range []int{0, 1, 64, 1024} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			d := newDispatcher(nil, nil, Config{})
			pending := pendingOperations(count)
			b.ReportAllocs()
			for b.Loop() {
				d.subscriptions = pending
				d.cancelAll()
			}
		})
	}
}
