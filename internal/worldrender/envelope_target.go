package worldrender

import (
	"math"
	"slices"

	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

const (
	voicingFromHz, voicingToHz = 100.0, 1000.0
	noiseShare                 = 0.5
	voicedOnsetMS              = 25.0
)

func applyEnvelopeTarget(target *spectralenvelope.Target, levels []PhoneLevel, sampleRate int, features *worldFeatures) []PhoneLevel {
	if target == nil {
		return levels
	}
	recorded := envelopeTrack(levels, sampleRate, features)
	difference := spectralenvelope.Difference(recorded, *target)
	unvoicePhones(target, recorded.Voiced, features)
	aperiodicity := slices.Clone(features.Aperiodicity)
	spectralenvelope.Apply(features.Spectrum, features.Aperiodicity, features.F0, difference, features.FFTSize, sampleRate)
	if target.Approximate {
		keepVoicedNoise(target.Phones, aperiodicity, features)
	}
	return limitLoudness(target.Phones, levels, recorded, envelopeTrack(levels, sampleRate, features))
}

func keepVoicedNoise(phones []spectralenvelope.Phone, aperiodicity []float64, features *worldFeatures) {
	bins := features.FFTSize/2 + 1
	for _, phone := range phones {
		switch phone.Manner {
		case spectralenvelope.Fricative, spectralenvelope.Affricate, spectralenvelope.Stop:
			if first, last := phoneFrames(phone, features); phone.Voiced && first < last {
				copy(features.Aperiodicity[first*bins:last*bins], aperiodicity[first*bins:])
			}
		}
	}
}

func phoneFrames(phone spectralenvelope.Phone, features *worldFeatures) (first, last int) {
	period := features.periodMS()
	return max(0, int(math.Round(phone.StartMS/period))), min(features.Frames, int(math.Round(phone.EndMS/period)))
}

func unvoicePhones(target *spectralenvelope.Target, voiced []bool, features *worldFeatures) {
	bins := features.FFTSize/2 + 1
	for _, phone := range target.Phones {
		if phone.Voiced {
			continue
		}
		first, last := phoneFrames(phone, features)
		kept := first
		if phone.Manner == spectralenvelope.Affricate {
			kept = last
		} else if target.Approximate {
			kept = min(last, first+int(voicedOnsetMS/features.periodMS()))
		}
		for first < kept && voiced[first] {
			first++
		}
		for i := first * bins; i < last*bins; i++ {
			features.Aperiodicity[i] = 1
		}
	}
}

func limitLoudness(phones []spectralenvelope.Phone, levels []PhoneLevel, recorded, corrected spectralenvelope.Track) []PhoneLevel {
	levels = slices.Clone(levels)
	before, after := recorded.PhoneLoudness(phones), corrected.PhoneLoudness(phones)
	for i, phone := range phones {
		limit := max(before[i], phone.Loudness)
		if phone.Loudness == 0 || after[i] <= limit {
			continue
		}
		for k := range levels {
			if center := (levels[k].StartMS + levels[k].EndMS) / 2; center >= phone.StartMS && center < phone.EndMS {
				levels[k].LevelDB -= spectralenvelope.LoudnessDB(after[i]/limit) / phoneLevelStrength
			}
		}
	}
	return levels
}

func envelopeTrack(levels []PhoneLevel, sampleRate int, features *worldFeatures) spectralenvelope.Track {
	track := spectralenvelope.NewTrack(features.Spectrum, features.F0, features.FFTSize, sampleRate, features.periodMS())
	addPhoneLevels(track.LevelDB, levels, features)
	unvoiceNoise(track.Voiced, sampleRate, features)
	return track
}

func unvoiceNoise(voiced []bool, sampleRate int, features *worldFeatures) {
	bins, binHz := features.FFTSize/2+1, float64(sampleRate)/float64(features.FFTSize)
	first, last := int(voicingFromHz/binHz)+1, int(voicingToHz/binHz)
	for frame := range voiced {
		power, noise := 0.0, 0.0
		for i := frame*bins + first; i <= frame*bins+last; i++ {
			power += features.Spectrum[i]
			noise += features.Spectrum[i] * features.Aperiodicity[i] * features.Aperiodicity[i]
		}
		voiced[frame] = voiced[frame] && noise < noiseShare*power
	}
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
