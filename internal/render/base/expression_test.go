package base

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestEffectiveVolumeCombinesResamplerOverrideAndEnergy(t *testing.T) {
	for _, test := range []struct {
		name string
		unit plan.Unit
		want float64
	}{
		{"default", plan.Unit{Role: "mora"}, 1},
		{"energy only", plan.Unit{Role: "mora", EnergyFactor: 0.5}, 0.5},
		{"override only", plan.Unit{Role: "mora", ResamplerVolume: 70, ResamplerVolumeOverride: true}, 0.7},
		{"override and energy", plan.Unit{Role: "mora", ResamplerVolume: 80, ResamplerVolumeOverride: true, EnergyFactor: 0.5}, 0.4},
		{"capped", plan.Unit{Role: "mora", ResamplerVolume: 200, ResamplerVolumeOverride: true, EnergyFactor: 1.3}, 1.5},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := EffectiveVolumeGain(test.unit, 1); math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("gain = %g, want %g", got, test.want)
			}
		})
	}
	transition := plan.Unit{Role: "transition", ResamplerVolume: 100, ResamplerVolumeOverride: true, EnergyFactor: 0.5}
	if got := EffectiveVolumeGain(transition, 0.35); math.Abs(got-0.175) > 1e-9 {
		t.Fatalf("transition gain = %g, want 0.175", got)
	}
	if got := basePhoneVolume(&plan.Unit{Role: "mora", ResamplerVolume: 80, ResamplerVolumeOverride: true, EnergyFactor: 0.5}, 1); got != 80 {
		t.Fatalf("world base volume = %g, want 80 before energy", got)
	}
}
