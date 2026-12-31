package speechtiming

import (
	"math"
	"reflect"
	"testing"
)

func TestPointwiseKeepsBiasOrderAndRemainingOutput(t *testing.T) {
	got := pointwise([]float32{-1e8, 1e8, 1}, 1, 3,
		[]float32{1, 1, 1, 1, 0, 1, 0, 1, 1, 0, 0, 2, 1, 1, 1},
		[]float32{1, 1, 1, 1, 1}, 5)
	want := []float32{1, -1e8, 1e8, 3, 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pointwise = %v, want %v", got, want)
	}
}

func TestWarpKeepsIdenticalTargetAndProtectsEnds(t *testing.T) {
	frames := 60
	rows := make([][]float64, frames)
	for frame := range rows {
		rows[frame] = []float64{math.Sin(float64(frame) * 0.3), math.Cos(float64(frame) * 0.17)}
	}
	mapping := warpMap(rows, rows, []float64{20, 40}, frames)
	for frame, value := range mapping {
		if math.Abs(value-float64(frame)) > 1e-9 {
			t.Fatalf("identity mapping[%d] = %v", frame, value)
		}
	}
	weight := protectPhraseEnds(100, []float64{0.1, 0.3, 0.5}, []float64{0.62})
	if weight[20] != 1 || weight[38] != 0 || weight[64] != 0 || weight[65] != 1 {
		t.Fatalf("weights = %v", weight)
	}
	if weight[35] <= 0 || weight[35] >= 1 {
		t.Fatalf("ramp weight = %v", weight[35])
	}
}
