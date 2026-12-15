//go:build !js

package reference

import (
	"github.com/yh2237/UtauTTS/internal/tts"
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestReferenceUnitAdjustmentsSkipPauses(t *testing.T) {
	morae := []linguistics.Mora{{Text: "a"}, {Pause: true}, {Text: "i"}}
	pitch, volume, right := 2.0, 50, 60
	cents, gain, pan, err := referenceUnitAdjustments(tts.Config{UnitOverrides: []plan.UnitOverride{
		{Index: 1, PitchFactor: &pitch, ResamplerVolume: &volume, Pan: &right},
	}}, morae)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(cents[2]-1200) > 1e-9 || gain[2] != 0.5 || pan[2] != 60 || len(cents) != 1 || len(gain) != 1 || len(pan) != 1 {
		t.Fatalf("cents = %v, gain = %v, pan = %v", cents, gain, pan)
	}
	if _, _, _, err := referenceUnitAdjustments(tts.Config{UnitOverrides: []plan.UnitOverride{{Index: 2}}}, morae); err == nil {
		t.Fatal("out-of-range unit was accepted")
	}
	first := 0
	if _, _, pan, err := referenceUnitAdjustments(tts.Config{UnitOverrides: []plan.UnitOverride{
		{Position: &first, Role: "mora", Ordinal: 1, Pan: &right},
	}}, morae); err != nil || len(pan) != 0 {
		t.Fatalf("second unit of a mora was applied: pan = %v, err = %v", pan, err)
	}
	segments := moraPanSegments(morae, []float64{100, 50, 100}, pan, 30)
	want := []tts.PanSegment{{StartMS: 30, Pan: 0}, {StartMS: 180, Pan: 60}}
	if len(segments) != len(want) || segments[0] != want[0] || segments[1] != want[1] {
		t.Fatalf("segments = %v, want %v", segments, want)
	}
}

func TestReferenceUnitAdjustmentsValidateAndRejectUnsupportedFields(t *testing.T) {
	morae := []linguistics.Mora{{Text: "a"}, {Pause: true}, {Text: "i"}}
	left := 0
	offset := 10.0
	flags := "g-5"
	negative := -1
	for name, overrides := range map[string][]plan.UnitOverride{
		"offset":   {{Index: 0, OffsetMS: &offset}},
		"flags":    {{Index: 0, Flags: &flags}},
		"negative": {{Position: &negative, Pan: intPtr(30)}},
		"role":     {{Index: 0, Role: "unknown"}},
		"energy":   {{Index: 0, EnergyFactor: new(0.0)}},
	} {
		if _, _, _, err := referenceUnitAdjustments(tts.Config{UnitOverrides: overrides}, morae); err == nil {
			t.Errorf("%s override was accepted", name)
		}
	}
	if _, _, _, err := referenceUnitAdjustments(tts.Config{UnitOverrides: []plan.UnitOverride{
		{Index: 0, Pan: intPtr(10)}, {Position: &left, Pan: intPtr(20)},
	}}, morae); err == nil {
		t.Fatal("duplicate unit override was accepted")
	}
	if _, _, pan, err := referenceUnitAdjustments(tts.Config{UnitOverrides: []plan.UnitOverride{
		{Position: &left, Role: "transition", Pan: intPtr(40)},
	}}, morae); err != nil || len(pan) != 0 {
		t.Fatalf("missing transition role = %v, %v", pan, err)
	}
}

func intPtr(value int) *int { return &value }

func TestMoraEnvelopeRampsAtBoundaries(t *testing.T) {
	envelope := moraEnvelope([]float64{100, 100}, map[int]float64{1: 2}, 1)
	for ms, want := range map[float64]float64{50: 1, 100: 1.5, 150: 2, 90: 1, 110: 2} {
		if got := envelope(ms); math.Abs(got-want) > 1e-9 {
			t.Errorf("envelope(%v) = %v, want %v", ms, got, want)
		}
	}
	if moraEnvelope([]float64{100}, nil, 1) != nil {
		t.Fatal("empty values should give no envelope")
	}
}
