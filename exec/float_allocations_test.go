//go:build !race

package exec

import (
	"math"
	"testing"
)

func TestFloat64CoercionReusesInput(t *testing.T) {
	for _, value := range []any{1.25, math.MaxFloat64, math.Copysign(0, -1)} {
		allocs := testing.AllocsPerRun(100, func() {
			input, err := coerceFloatInput(value)
			if err != nil || math.Float64bits(input.(float64)) != math.Float64bits(value.(float64)) {
				t.Fatalf("float input %v returned %v, %v", value, input, err)
			}
			output, err := coerceFloatOutput(value)
			if err != nil || math.Float64bits(output.(float64)) != math.Float64bits(value.(float64)) {
				t.Fatalf("float output %v returned %v, %v", value, output, err)
			}
		})
		if allocs != 0 {
			t.Fatalf("float64 %v allocated %v times", value, allocs)
		}
	}
}
