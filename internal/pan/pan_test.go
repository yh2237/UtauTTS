package pan

import (
	"math"
	"testing"
)

func TestGainsKeepCenterAndNearSide(t *testing.T) {
	for _, test := range []struct{ value, left, right float64 }{
		{0, 1, 1},
		{-100, 1, 0},
		{100, 0, 1},
		{50, math.Cos(math.Pi / 4), 1},
		{-150, 1, 0},
	} {
		left, right := Gains(test.value)
		exact := test.value == 0 || math.Abs(test.value) >= 100
		if exact && (left != test.left || right != test.right) ||
			math.Abs(left-test.left) > 1e-12 || math.Abs(right-test.right) > 1e-12 {
			t.Errorf("Gains(%v) = %v/%v, want %v/%v", test.value, left, right, test.left, test.right)
		}
	}
}
