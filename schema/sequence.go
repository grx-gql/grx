package schema

import (
	"iter"
	"reflect"
)

// Sequence is a lazy list resolver result. Return immediately when yield
// returns false. Open resources inside the function and defer cleanup there.
// Each non-nil error represents one failed item at the current index.
type Sequence[T any] func(yield func(T, error) bool)

// ListSource lets the executor consume a Sequence without per-item reflection.
type ListSource interface {
	listElement() reflect.Type
	Items() iter.Seq2[any, error]
}

func (Sequence[T]) listElement() reflect.Type { return reflect.TypeFor[T]() }

// Items adapts the producer to the executor's heterogeneous completion path.
func (seq Sequence[T]) Items() iter.Seq2[any, error] {
	if seq == nil {
		return nil
	}
	return func(yield func(any, error) bool) {
		seq(func(value T, err error) bool { return yield(value, err) })
	}
}
