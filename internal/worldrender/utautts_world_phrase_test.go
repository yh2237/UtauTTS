package worldrender

import (
	"math"
	"reflect"
	"testing"
)

func TestWorldMixIsOrderIndependentAndPreservesFade(t *testing.T) {
	makeUnit := func(f0, ap float64) preparedWorldUnit {
		return preparedWorldUnit{cached: cachedWorldUnit{duration: 20, features: worldFeatures{Frames: 2, FFTSize: 2, F0: []float64{f0, f0}, Spectrum: []float64{1, 1, 1, 1}, Aperiodicity: []float64{ap, ap, ap, ap}}}}
	}
	u := Unit{LengthMS: 40, FadeInMS: 40, RequiredLengthMS: 40, ConsonantVelocity: 100, Volume: 100}
	in := phraseInput{F0Curve: []float64{200, 200, 200}, Units: []Unit{u, u}}
	a, b := makeUnit(200, .1), makeUnit(0, .9)
	ab := mixWorldFeatures(in, []preparedWorldUnit{a, b}, 2, 1)
	ba := mixWorldFeatures(in, []preparedWorldUnit{b, a}, 2, 1)
	if !reflect.DeepEqual(ab, ba) {
		t.Fatalf("order-dependent mix: %+v / %+v", ab, ba)
	}
	if math.Abs(ab.Spectrum[2]-.5) > 1e-10 {
		t.Fatal("fade was normalized away")
	}
	if math.Abs(ab.Aperiodicity[2]-math.Sqrt(.505)) > 1e-10 {
		t.Fatal("aperiodic energy was not conserved")
	}
}

func flatPreparedUnits(count int) []preparedWorldUnit {
	prepared := make([]preparedWorldUnit, count)
	for index := range prepared {
		prepared[index] = preparedWorldUnit{cached: cachedWorldUnit{duration: 20, features: worldFeatures{
			Frames: 2, FFTSize: 2, F0: []float64{200, 200}, Spectrum: []float64{1, 1, 1, 1}, Aperiodicity: []float64{.2, .2, .2, .2},
		}}}
	}
	return prepared
}

func TestWorldMixOverlappingGain(t *testing.T) {
	for _, tc := range []struct {
		name   string
		units  []Unit
		energy float64
	}{
		{"normalizes overlap", []Unit{{Volume: 100}, {Volume: 100}}, 1},
		{"legacy keeps overlap", []Unit{{Volume: 100, LegacyMix: true}, {Volume: 100, LegacyMix: true}}, 2},
		{"legacy applies energy factor", []Unit{{Volume: 100, EnergyFactor: .5, LegacyMix: true}}, .25},
		{"energy factor scales amplitude", []Unit{{Volume: 100, EnergyFactor: .5}}, .25},
		{"normalizes before energy", []Unit{{Volume: 100, EnergyFactor: .5}, {Volume: 100, EnergyFactor: .5}}, .25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for index := range tc.units {
				tc.units[index].LengthMS, tc.units[index].RequiredLengthMS = 20, 20
			}
			input := phraseInput{F0Curve: []float64{200, 200}, Units: tc.units}
			result := mixWorldFeatures(input, flatPreparedUnits(len(tc.units)), 2, 1)
			if math.Abs(result.Spectrum[0]-tc.energy) > 1e-9 {
				t.Fatalf("spectrum = %f, want %f", result.Spectrum[0], tc.energy)
			}
			if len(tc.units) == 2 && math.Abs(result.Aperiodicity[0]-.2) > 1e-9 {
				t.Fatalf("aperiodicity = %f, want .2", result.Aperiodicity[0])
			}
		})
	}
}

func TestWorldEnvelopeWeight(t *testing.T) {
	fade := Unit{LengthMS: 200, FadeInMS: 50, FadeOutMS: 50}
	if got := worldEnvelopeWeight(fade, 25); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("fade-in weight = %f, want 0.5", got)
	}
	points := Unit{LengthMS: 150, FadeInMS: 50, Envelope: []EnvelopePoint{
		{XMS: -100, Y: 0}, {XMS: -50, Y: 1}, {XMS: 0, Y: 1}, {XMS: 50, Y: 0},
	}}
	for at, want := range map[float64]float64{0: 0, 75: 1, 125: .5} {
		if got := worldEnvelopeWeight(points, at); math.Abs(got-want) > 1e-9 {
			t.Fatalf("UTAU envelope at %v = %f, want %f", at, got, want)
		}
	}
	points.LegacyMix = true
	if got := worldEnvelopeWeight(points, 25); math.Abs(got-.5) > 1e-9 {
		t.Fatalf("legacy envelope weight = %f, want .5", got)
	}
}

func TestWorldUnitAmplitudeGainRestoresNeutralDefaults(t *testing.T) {
	if got := worldUnitAmplitudeGain(Unit{}); math.Abs(got-1) > 1e-9 {
		t.Fatalf("neutral gain = %f, want 1", got)
	}
	if got := worldUnitAmplitudeGain(Unit{Volume: 0, VolumeSet: true}); got != 0 {
		t.Fatalf("explicit zero gain = %f, want 0", got)
	}
	if got := worldUnitAmplitudeGain(Unit{Volume: 50, EnergyFactor: .8}); math.Abs(got-.4) > 1e-9 {
		t.Fatalf("combined gain = %f, want .4", got)
	}
	if got := worldUnitAmplitudeGain(Unit{Volume: 50, EnergyFactor: .8, LegacyMix: true}); math.Abs(got-.4) > 1e-9 {
		t.Fatalf("legacy combined gain = %f, want .4", got)
	}
}

func TestMapWorldFeatureTimeAppliesFractionalOtoOffset(t *testing.T) {
	entry := cachedWorldUnit{duration: 300}
	item := Unit{ConsonantMS: 100, RequiredLengthMS: 100, ConsonantVelocity: 100, OffsetMS: 3}
	if got := mapWorldFeatureTime(item, entry, 20); math.Abs(got-23) > 1e-9 {
		t.Fatalf("feature source time = %f, want 23", got)
	}
	item.LegacyMix = true
	if got := mapWorldFeatureTime(item, entry, 20); math.Abs(got-20) > 1e-9 {
		t.Fatalf("legacy feature source time = %f, want 20", got)
	}
	item.LegacyMix = false
	item.OffsetMS = 0
	item.ConsonantMS, item.RequiredLengthMS = 70, 180
	item.Speech = &SpeechTiming{SourceOnsetMS: 50, TargetOnsetMS: 50}
	if got := mapWorldFeatureTime(item, entry, 20); math.Abs(got-20) > 1e-9 {
		t.Fatalf("speech-retimed source time = %f, want 20", got)
	}
}

func TestMapWorldSourceTimePreservesConsonantAndStretchesTail(t *testing.T) {
	item := Unit{ConsonantMS: 100, RequiredLengthMS: 500, ConsonantVelocity: 100}
	mapping, ok := worldSpeechAnchors(item, 300)
	if got := mapWorldSourceTimePrepared(item, 300, 80, mapping, ok); got != 80 {
		t.Fatalf("consonant time = %f, want 80", got)
	}
	if got := mapWorldSourceTimePrepared(item, 300, 300, mapping, ok); math.Abs(got-200) > 1e-9 {
		t.Fatalf("stretched tail time = %f, want 200", got)
	}
}

func TestRepairWorldFeatureGapsFillsOnlyOverlappingLegacyBoundary(t *testing.T) {
	input := phraseInput{F0Curve: make([]float64, 12), Units: []Unit{
		{LegacyMix: true, PositionMS: 0, LengthMS: 80, RequiredLengthMS: 80, ConsonantMS: 10, Volume: 100},
		{LegacyMix: true, GapRepair: true, PositionMS: 50, LengthMS: 80, RequiredLengthMS: 80, ConsonantMS: 10, Volume: 101},
	}}
	for index := range input.F0Curve {
		input.F0Curve[index] = 200
	}
	prepared := []preparedWorldUnit{
		{cached: cachedWorldUnit{duration: 120, features: worldFeatures{Frames: 12, FFTSize: 2, F0: make([]float64, 12), Spectrum: make([]float64, 12*2), Aperiodicity: make([]float64, 12*2)}}},
		{cached: cachedWorldUnit{duration: 120, features: worldFeatures{Frames: 12, FFTSize: 2, F0: make([]float64, 12), Spectrum: make([]float64, 12*2), Aperiodicity: make([]float64, 12*2)}}},
	}
	for index := range prepared {
		for frame := range prepared[index].cached.features.F0 {
			prepared[index].cached.features.F0[frame] = 200
		}
	}
	features := worldFeatures{Frames: 12, FFTSize: 2, F0: make([]float64, 12), Spectrum: make([]float64, 12*2), Aperiodicity: make([]float64, 12*2)}
	for frame := range features.F0 {
		features.F0[frame] = 200
		for bin := 0; bin < 2; bin++ {
			features.Spectrum[frame*2+bin] = 1
			features.Aperiodicity[frame*2+bin] = .2
		}
	}
	for frame := 5; frame < 8; frame++ {
		features.F0[frame] = 0
	}
	if got := repairWorldFeatureGaps(input, prepared, &features); got != 1 {
		t.Fatalf("repaired gaps = %d, want 1", got)
	}
	for frame := 5; frame < 8; frame++ {
		if features.F0[frame] <= 71 {
			t.Fatalf("gap frame %d remained unvoiced", frame)
		}
	}

	input.Units[1].PositionMS = 90
	features.F0[5], features.F0[6], features.F0[7] = 0, 0, 0
	if got := repairWorldFeatureGaps(input, prepared, &features); got != 0 {
		t.Fatalf("non-overlapping boundary was repaired %d times", got)
	}

	input.Units[1].PositionMS = 50
	for frame := range features.F0 {
		features.F0[frame] = 200
	}
	features.F0[6] = 0
	if got := repairWorldFeatureGaps(input, prepared, &features); got != 0 {
		t.Fatalf("single-frame dip was repaired %d times", got)
	}

	input.Units[1].GapRepair = false
	features.F0[5], features.F0[6], features.F0[7] = 0, 0, 0
	if got := repairWorldFeatureGaps(input, prepared, &features); got != 0 {
		t.Fatalf("disabled boundary was repaired %d times", got)
	}
}

func TestRepairWorldFeatureGapsSkipsNonFiniteF0(t *testing.T) {
	input := phraseInput{F0Curve: []float64{200, 200, 200}, Units: []Unit{{LegacyMix: true, LengthMS: 30, RequiredLengthMS: 30}}}
	prepared := []preparedWorldUnit{{cached: cachedWorldUnit{duration: 30, features: worldFeatures{Frames: 3, FFTSize: 2,
		F0: []float64{200, 200, 200}, Spectrum: make([]float64, 6), Aperiodicity: make([]float64, 6)}}}}
	features := worldFeatures{Frames: 3, FFTSize: 2, F0: []float64{math.NaN(), 73, 200}, Spectrum: make([]float64, 6), Aperiodicity: make([]float64, 6)}
	repairWorldFeatureGaps(input, prepared, &features)
}

func TestRepairWorldFeatureGapsFillsSpectralDip(t *testing.T) {
	input := phraseInput{F0Curve: make([]float64, 30), Units: []Unit{
		{LegacyMix: true, PositionMS: 0, LengthMS: 170, RequiredLengthMS: 170, ConsonantMS: 10, Volume: 100},
		{LegacyMix: true, GapRepair: true, PositionMS: 100, LengthMS: 170, RequiredLengthMS: 170, ConsonantMS: 10, Volume: 100},
	}}
	prepared := make([]preparedWorldUnit, 2)
	for index := range input.F0Curve {
		input.F0Curve[index] = 200
	}
	for index := range prepared {
		prepared[index].cached = cachedWorldUnit{duration: 300, features: worldFeatures{
			Frames: 30, FFTSize: 2, F0: make([]float64, 30), Spectrum: make([]float64, 30*2), Aperiodicity: make([]float64, 30*2),
		}}
		for frame := range prepared[index].cached.features.F0 {
			prepared[index].cached.features.F0[frame] = 200
		}
	}
	features := worldFeatures{Frames: 30, FFTSize: 2, F0: make([]float64, 30), Spectrum: make([]float64, 30*2), Aperiodicity: make([]float64, 30*2)}
	for frame := range features.F0 {
		features.F0[frame] = 200
		for bin := 0; bin < 2; bin++ {
			features.Spectrum[frame*2+bin] = 1
			features.Aperiodicity[frame*2+bin] = .2
		}
	}
	for frame := 10; frame < 16; frame++ {
		features.Spectrum[frame*2], features.Spectrum[frame*2+1] = .001, .001
	}
	if got := repairWorldFeatureGaps(input, prepared, &features); got != 1 {
		t.Fatalf("spectral dip repairs = %d, want 1", got)
	}
	for frame := 10; frame < 16; frame++ {
		if features.Spectrum[frame*2] <= .01 {
			t.Fatalf("spectral dip frame %d remained weak", frame)
		}
	}
	for frame := range features.F0 {
		for bin := 0; bin < 2; bin++ {
			features.Spectrum[frame*2+bin] = 1
		}
	}
	for frame := 20; frame < 26; frame++ {
		features.Spectrum[frame*2], features.Spectrum[frame*2+1] = .001, .001
	}
	if got := repairWorldFeatureGaps(input, prepared, &features); got != 0 {
		t.Fatalf("out-of-boundary spectral dip was repaired %d times", got)
	}
}

func TestWorldFeatureCacheIsBounded(t *testing.T) {
	cache := newWorldFeatureCache(2)
	cache.put("a", cachedWorldUnit{})
	cache.put("b", cachedWorldUnit{})
	if _, found := cache.get("a"); !found {
		t.Fatal("recent entry was not found")
	}
	cache.put("c", cachedWorldUnit{})
	if _, found := cache.get("b"); found {
		t.Fatal("least recently used entry was not evicted")
	}
}

func TestWorldFeatureCacheAlsoUsesMemoryLimit(t *testing.T) {
	cache := newWorldFeatureCacheWithLimit(10, 100)
	value := cachedWorldUnit{features: worldFeatures{F0: make([]float64, 10)}}
	cache.put("a", value)
	cache.put("b", value)
	if _, found := cache.get("a"); found {
		t.Fatal("entry beyond the memory limit was not evicted")
	}
	if _, found := cache.get("b"); !found {
		t.Fatal("newest entry was evicted")
	}
	if cache.bytes > cache.maxBytes {
		t.Fatalf("cache bytes = %d, limit = %d", cache.bytes, cache.maxBytes)
	}
}

func TestParallelWorldFeatureMixMatchesSequentialMix(t *testing.T) {
	input, prepared, fftSize := worldMixFixture()
	sequential := mixWorldFeatures(input, prepared, fftSize, 1)
	parallel := mixWorldFeatures(input, prepared, fftSize, 4)
	if !reflect.DeepEqual(parallel, sequential) {
		t.Fatal("parallel feature mix differs from sequential mix")
	}
}

func worldMixFixture() (phraseInput, []preparedWorldUnit, int) {
	const frames, sourceFrames, fftSize = 240, 80, 512
	bins := fftSize/2 + 1
	input := phraseInput{F0Curve: make([]float64, frames)}
	prepared := make([]preparedWorldUnit, 12)
	for frame := range input.F0Curve {
		input.F0Curve[frame] = 180 + float64(frame%20)
	}
	for unitIndex := range prepared {
		features := worldFeatures{
			Frames: sourceFrames, FFTSize: fftSize,
			F0: make([]float64, sourceFrames), Spectrum: make([]float64, sourceFrames*bins),
			Aperiodicity: make([]float64, sourceFrames*bins),
		}
		for frame := range features.F0 {
			features.F0[frame] = 180 + float64(unitIndex)
		}
		for index := range features.Spectrum {
			features.Spectrum[index] = 0.1 + float64((index+unitIndex)%17)/20
			features.Aperiodicity[index] = 0.05 + float64((index+unitIndex)%11)/20
		}
		input.Units = append(input.Units, Unit{
			PositionMS: float64(unitIndex * 160), LengthMS: 800,
			RequiredLengthMS: 800, ConsonantMS: 100, ConsonantVelocity: 100,
			FadeInMS: 40, FadeOutMS: 60, Volume: 100,
		})
		prepared[unitIndex] = preparedWorldUnit{cached: cachedWorldUnit{
			features: features, duration: sourceFrames * worldFramePeriodMS,
		}}
	}
	return input, prepared, fftSize
}
