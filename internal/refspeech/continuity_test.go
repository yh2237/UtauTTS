package refspeech

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/yh2237/UtauIDX/index"
)

type audioTestWorld struct {
	f0 []float64
}

func (*audioTestWorld) Analyze(samples []float64, rate int, frameMS, _ float64) ([]float64, []float64, []float64, int, error) {
	const fftSize = 512
	rows := int(float64(len(samples))*1000/float64(rate)/frameMS) + 1
	spectrum := make([]float64, rows*(fftSize/2+1))
	ap := make([]float64, len(spectrum))
	for i := range spectrum {
		spectrum[i], ap[i] = 1, 0.2
	}
	return make([]float64, rows), spectrum, ap, fftSize, nil
}

func (w *audioTestWorld) Synthesize(f0, spectrum, ap []float64, fftSize, sampleRate int, frameMS float64) ([]float64, error) {
	w.f0 = slices.Clone(f0)
	return []float64{0.1, -0.1}, nil
}

func TestSpeakAudioRejectsInvalidContinuityBonus(t *testing.T) {
	for _, bonus := range []float64{-0.1, math.NaN(), math.Inf(1)} {
		_, err := (&Engine{}).SpeakAudio(&index.Index{}, &audioTestWorld{}, []float64{0.1}, 24000,
			AudioOptions{ContinuityBonus: &bonus})
		if err == nil || !strings.Contains(err.Error(), "continuity bonus") {
			t.Fatalf("continuity bonus %g not validated: %v", bonus, err)
		}
	}
}
