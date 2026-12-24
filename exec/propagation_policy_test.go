package exec

import (
	"context"
	"testing"

	"github.com/grx-gql/grx/schema"
)

func TestPropagationPolicyIsScopedToExecutorAndOperation(t *testing.T) {
	nullable := &schema.Scalar{TypeName: "String"}
	required := &schema.NonNull{OfType: nullable}
	e := &Executor{allowPartialData: true}
	other := &Executor{allowPartialData: true}
	strict := &Executor{}
	ctx := context.WithValue(t.Context(), propagationKey{e}, true)

	if e.propagates(ctx, required) || e.propagates(t.Context(), nullable) {
		t.Fatal("nullable or opted-in result invalidated its parent")
	}
	if !e.propagates(t.Context(), required) || !other.propagates(ctx, required) {
		t.Fatal("partial data leaked to another operation or executor")
	}
	if !strict.propagates(context.WithValue(ctx, propagationKey{strict}, true), required) {
		t.Fatal("partial data enabled without executor opt-in")
	}
}
