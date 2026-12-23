package base

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestApplyTonePitchMovesReferenceToTone(t *testing.T) {
	factors := []float64{1, 1.5}
	ApplyTonePitch(&plan.Plan{Tone: "A4"}, factors, 220)
	if math.Abs(factors[0]-2) > 1e-9 || math.Abs(factors[1]-3) > 1e-9 {
		t.Fatalf("factors = %v", factors)
	}
	factors = []float64{1, 1.5}
	ApplyTonePitch(&plan.Plan{}, factors, 220)
	if factors[0] != 1 || factors[1] != 1.5 {
		t.Fatalf("unspecified tone changed factors: %v", factors)
	}
}

func TestUnitPitchHoldsThroughTheMoraAndRampsAtItsEdges(t *testing.T) {
	synthesisPlan := &plan.Plan{Units: []plan.Unit{
		{Role: "transition", NoteStartMS: 100, DurationMS: 40, PitchFactor: 4},
		{Role: "mora", NoteStartMS: 100, DurationMS: 200, PitchFactor: 2},
		{Role: "ending", NoteStartMS: 250, DurationMS: 50, PitchFactor: 2},
		{Role: "mora", NoteStartMS: 300, DurationMS: 200, PitchFactor: math.Pow(2, -0.5)},
	}}
	unitPitch := NewUnitPitch(synthesisPlan, true)
	for _, check := range []struct{ timeMS, cents float64 }{
		{85, 0}, {90, 0}, {95, 300}, {100, 600}, {105, 900}, {110, 1200},
		{200, 1200}, {290, 1200}, {300, 300}, {310, -600}, {400, -600},
		{500, -300}, {510, 0},
	} {
		got := 1200 * math.Log2(unitPitch.FactorAt(check.timeMS))
		if math.Abs(got-check.cents) > 1e-9 {
			t.Fatalf("cents at %v = %v, want %v", check.timeMS, got, check.cents)
		}
	}
}

func TestAnalyzeIntonationFromPitchesIgnoresNonFiniteInputs(t *testing.T) {
	p := &plan.Plan{Units: []plan.Unit{{Role: "mora", Position: 0, DurationMS: 100, PitchFactor: 1}}}
	phones := []RenderPhone{{NoteStartMS: 0, DurationMS: 100}}
	factors := AnalyzeIntonationFromPitches(p, phones, []float64{math.Inf(1)}, 1)
	if len(factors) != 1 || math.IsNaN(factors[0]) || math.IsInf(factors[0], 0) {
		t.Fatalf("factors = %v", factors)
	}
}

func TestUnitPitchIsNilWithoutPIT(t *testing.T) {
	synthesisPlan := &plan.Plan{Units: []plan.Unit{{Role: "mora", NoteStartMS: 0, DurationMS: 100, PitchFactor: 1}}}
	if NewUnitPitch(synthesisPlan, true) != nil {
		t.Fatal("PIT of 1 made a pitch envelope")
	}
	synthesisPlan.Units[0].PitchFactor = 2
	if NewUnitPitch(synthesisPlan, false) != nil {
		t.Fatal("pitch off made a pitch envelope")
	}
	if (*UnitPitch)(nil).FactorAt(50) != 1 {
		t.Fatal("nil envelope changed the pitch")
	}
}

func TestPitchBaseTrackMatchesF0AtTime(t *testing.T) {
	phones := make([]RenderPhone, 50)
	pitches := make([]float64, 50)
	factors := make([]float64, 50)
	for i := range phones {
		phones[i] = RenderPhone{NoteStartMS: float64(i * 80), DurationMS: 80}
		pitches[i] = 180 + float64(i%7)*15
		factors[i] = 0.9 + float64(i%5)*0.05
	}
	track := PitchBaseTrack(phones, pitches, factors, 220, -20, 5, 850)
	for frame, got := range track.Hz {
		want := F0AtTime(phones, pitches, factors, 220, -20+float64(frame)*5)
		if math.Abs(got-want) > 1e-12 {
			t.Fatalf("frame %d: got %g, want %g", frame, got, want)
		}
	}
}

func TestUnitPitchHandlesOverlappingSpans(t *testing.T) {
	synthesisPlan := &plan.Plan{Units: []plan.Unit{
		{Role: "mora", NoteStartMS: 200, DurationMS: 100, PitchFactor: 1.5},
		{Role: "mora", NoteStartMS: 0, DurationMS: 400, PitchFactor: 2},
		{Role: "mora", NoteStartMS: 350, DurationMS: 100, PitchFactor: 0.5},
	}}
	unitPitch := NewUnitPitch(synthesisPlan, true)
	for ms := -20.0; ms <= 480; ms += 5 {
		left, right := ms-unitPitchRampMS/2, ms+unitPitchRampMS/2
		wantCents := 0.0
		for _, u := range synthesisPlan.Units {
			if overlap := math.Min(right, u.NoteStartMS+u.DurationMS) - math.Max(left, u.NoteStartMS); overlap > 0 {
				wantCents += 1200 * math.Log2(u.PitchFactor) * overlap / unitPitchRampMS
			}
		}
		want := math.Pow(2, wantCents/1200)
		got := unitPitch.FactorAt(ms)
		if math.Abs(got-want) > 1e-12 {
			t.Fatalf("ms=%v: got %g, want %g", ms, got, want)
		}
	}
}

func TestPitchBaseTrackInterpolatesInLogFrequency(t *testing.T) {
	phones := []RenderPhone{{NoteStartMS: 0}, {NoteStartMS: 100}}
	curve := PitchBaseTrack(phones, []float64{200, 400}, []float64{1.03, 0.97}, 220, -20, 10, 13).Hz
	for frame, want := range map[int]float64{0: 206, 2: 206, 7: math.Sqrt(206 * 388), 12: 388} {
		if math.Abs(curve[frame]-want) > 0.01 {
			t.Errorf("frame %d = %.2f Hz, want %.2f", frame, curve[frame], want)
		}
	}
}
