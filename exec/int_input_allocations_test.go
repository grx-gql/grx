//go:build !race

package exec

import "testing"

func TestIntInputReusesValidatedValue(t *testing.T) {
	var raw any = 1234
	allocs := testing.AllocsPerRun(100, func() {
		if got, err := coerceIntInput(raw); err != nil || got != raw {
			t.Fatalf("coerceIntInput(%v) = %v, %v", raw, got, err)
		}
	})
	if allocs != 0 {
		t.Fatalf("validated int allocated %v times", allocs)
	}
}
