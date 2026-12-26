package render

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestRenderHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Render(nil, Config{Context: ctx})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestRenderRejectsInvalidConfiguration(t *testing.T) {
	t.Run("nonfinite pitch", testRenderRejectsNonFinitePitchCurve)
	t.Run("nonfinite timing", testRenderRejectsNonFiniteTimingConfiguration)
	t.Run("unsafe pitch range", testRenderRejectsUnsafePitchCurveRangeAndFrame)
}

func TestConstrainPitchCurveDoesNotMutateAndLimitsSlope(t *testing.T) {
	source := &PitchCurve{FrameMS: 10, Cents: []float64{0, 80, -80, 80, 0}}
	result := ConstrainPitchCurve(source, 20, 4)
	if source.Cents[1] != 80 || result == source {
		t.Fatal("pitch curve smoothing mutated its input")
	}
	for index := 1; index < len(result.Cents); index++ {
		if math.Abs(result.Cents[index]-result.Cents[index-1]) > 4.000001 {
			t.Fatalf("step %d is too steep: %f -> %f", index, result.Cents[index-1], result.Cents[index])
		}
	}
}

func testRenderRejectsNonFinitePitchCurve(t *testing.T) {
	for _, curve := range []*PitchCurve{
		{FrameMS: math.NaN(), Cents: []float64{0}},
		{FrameMS: 5, Cents: []float64{math.Inf(1)}},
	} {
		_, err := Render(&plan.Plan{Units: []plan.Unit{{}}}, Config{ApplyPitch: true, PitchCurve: curve})
		if err == nil {
			t.Fatalf("accepted non-finite curve: %+v", curve)
		}
	}
}

func testRenderRejectsNonFiniteTimingConfiguration(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := Render(&plan.Plan{Units: []plan.Unit{{}}}, Config{ReleaseMS: value})
		if err == nil {
			t.Fatalf("accepted non-finite release_ms %v", value)
		}
	}
}

func testRenderRejectsUnsafePitchCurveRangeAndFrame(t *testing.T) {
	for _, curve := range []*PitchCurve{
		{FrameMS: 0.01, Cents: []float64{0}},
		{FrameMS: 5, Cents: []float64{4801}},
		{FrameMS: 5, Cents: []float64{-4801}},
	} {
		_, err := Render(&plan.Plan{Units: []plan.Unit{{}}}, Config{ApplyPitch: true, PitchCurve: curve})
		if err == nil {
			t.Fatalf("accepted unsafe curve: %+v", curve)
		}
	}
}
