package worldrender

import (
	"math"
	"math/rand"
	"testing"
)

func TestVoicingStrengthTurnsOnlyAperiodicFramesIntoNoise(t *testing.T) {
	const rate, frames, bins = 44100, 40, 5
	random := rand.New(rand.NewSource(1))
	vowel, fricative := make([]float64, rate*2/5), make([]float64, rate*2/5)
	for i := range vowel {
		for harmonic := 1.0; harmonic <= 20; harmonic++ {
			vowel[i] += math.Cos(2*math.Pi*220*harmonic*float64(i)/rate) / harmonic
		}
		fricative[i] = random.NormFloat64()
	}
	aperiodicity := func(samples []float64, f0 float64) float64 {
		features := worldFeatures{Frames: frames, FFTSize: 2 * (bins - 1), F0: make([]float64, frames), Aperiodicity: make([]float64, frames*bins)}
		for i := range features.F0 {
			features.F0[i] = f0
		}
		for i := range features.Aperiodicity {
			features.Aperiodicity[i] = 0.1
		}
		applyVoicingStrength(samples, rate, &features)
		sum := 0.0
		for _, value := range features.Aperiodicity[5*bins : 35*bins] {
			sum += value
		}
		return sum / (30 * bins)
	}
	for _, f0 := range []float64{220, 180, 270} {
		if got := aperiodicity(vowel, f0); math.Abs(got-0.1) > 0.01 {
			t.Errorf("vowel with F0 %.0f: aperiodicity = %.3f, want 0.1", f0, got)
		}
	}
	if got := aperiodicity(fricative, 220); got < 0.9 {
		t.Errorf("fricative: aperiodicity = %.3f, want about 1", got)
	}
}

func BenchmarkApplyVoicingStrength(b *testing.B) {
	const rate, frames, bins = 44100, 100, 513
	random := rand.New(rand.NewSource(1))
	samples := make([]float64, rate/2)
	for i := range samples {
		samples[i] = random.NormFloat64()
	}
	baseAp := make([]float64, frames*bins)
	for i := range baseAp {
		baseAp[i] = 0.1
	}
	features := worldFeatures{
		Frames:       frames,
		FFTSize:      2 * (bins - 1),
		F0:           make([]float64, frames),
		Aperiodicity: make([]float64, frames*bins),
	}
	for i := range features.F0 {
		features.F0[i] = 220
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		copy(features.Aperiodicity, baseAp)
		applyVoicingStrength(samples, rate, &features)
	}
}
