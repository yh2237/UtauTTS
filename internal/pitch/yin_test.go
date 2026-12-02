package pitch

import (
	"math"
	"testing"

	dsppitch "github.com/yh2237/audiodsp/pitch"
)

func makeHarmonicWave(sampleRate int, durationSec, f0 float64, dc float64) []float64 {
	n := int(math.Round(durationSec * float64(sampleRate)))
	wave := make([]float64, n)
	for i := range n {
		t := float64(i) / float64(sampleRate)
		wave[i] = dc +
			0.50*math.Sin(2*math.Pi*f0*t) +
			0.25*math.Sin(2*math.Pi*2*f0*t+0.4) +
			0.12*math.Sin(2*math.Pi*3*f0*t+1.1) +
			0.05*math.Sin(2*math.Pi*4*f0*t+2.0)
	}
	return wave
}

func TestFFTMatchesReferenceYIN(t *testing.T) {
	rates := []int{16000, 22050, 44100, 48000}
	freqs := []float64{85.0, 123.4, 220.0, 261.63, 330.0, 440.0}
	var det Detector
	var ref dsppitch.Detector
	for _, rate := range rates {
		for _, freq := range freqs {
			wave := makeHarmonicWave(rate, 0.18, freq, 0.03)
			got := det.EstimateMedian(wave, rate)
			want := ref.EstimateMedian(wave, rate)
			if math.Abs(got-want) > 1e-6 {
				t.Fatalf("rate=%d freq=%.2f: got=%.9f want=%.9f diff=%.3e", rate, freq, got, want, math.Abs(got-want))
			}
		}
		odd := makeHarmonicWave(rate, 0.04, 195.5, -0.02)
		if len(odd)%2 == 0 {
			odd = odd[:len(odd)-1]
		}
		got := det.Estimate(odd, rate)
		want := ref.Estimate(odd, rate)
		if math.Abs(got-want) > 1e-6 {
			t.Fatalf("odd rate=%d: got=%.9f want=%.9f", rate, got, want)
		}
		silence := make([]float64, rate/10)
		if det.EstimateMedian(silence, rate) != 0 {
			t.Fatalf("silence rate=%d should be 0", rate)
		}
	}
}

func BenchmarkEstimateMedianFFT(b *testing.B) {
	wave := makeHarmonicWave(44100, 0.18, 220.0, 0)
	var det Detector
	b.ResetTimer()
	for range b.N {
		_ = det.EstimateMedian(wave, 44100)
	}
}

func BenchmarkEstimateMedianRef(b *testing.B) {
	wave := makeHarmonicWave(44100, 0.18, 220.0, 0)
	var ref dsppitch.Detector
	b.ResetTimer()
	for range b.N {
		_ = ref.EstimateMedian(wave, 44100)
	}
}
