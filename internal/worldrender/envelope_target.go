package worldrender

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

type EnvelopeTarget struct {
	Track spectralenvelope.Track
	Keep  []spectralenvelope.Span
}

func applyEnvelopeTarget(target *EnvelopeTarget, levels []PhoneLevel, sampleRate int, features *worldFeatures) {
	if target == nil {
		return
	}
	difference := spectralenvelope.Difference(envelopeTrack(levels, sampleRate, features), target.Track, target.Keep)
	spectralenvelope.Apply(features.Spectrum, features.Aperiodicity, features.F0, difference, features.FFTSize, sampleRate)
}

func envelopeTrack(levels []PhoneLevel, sampleRate int, features *worldFeatures) spectralenvelope.Track {
	track := spectralenvelope.NewTrack(features.Spectrum, features.F0, features.FFTSize, sampleRate, features.periodMS())
	addPhoneLevels(track.LevelDB, levels, features)
	return track
}

func addPhoneLevels(levelDB []float64, levels []PhoneLevel, features *worldFeatures) {
	period, bins := features.periodMS(), features.FFTSize/2+1
	energy := make([]float64, features.Frames+1)
	for frame := range features.Frames {
		power := 0.0
		for _, v := range features.Spectrum[frame*bins : (frame+1)*bins] {
			power += v
		}
		energy[frame+1] = energy[frame] + power/float64(bins)
	}
	curve, volumes := phoneLevelCurve(levels, float64(features.Frames)*period, func(startMS, endMS float64) float64 {
		first := min(max(0, int(math.Round(startMS/period))), features.Frames-1)
		last := min(max(first+1, int(math.Round(endMS/period))), features.Frames)
		return 10 * math.Log10((energy[last]-energy[first])/float64(last-first)+1e-12)
	})
	if curve == nil {
		return
	}
	for frame := range levelDB {
		ms := int(float64(frame) * period)
		levelDB[frame] += curve[ms] - 20*math.Log10(volumes[ms])
	}
}
