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
	closureDB                  = 15.0
	openReachMS                = 60.0
)

func applyEnvelopeTarget(target *spectralenvelope.Target, levels []PhoneLevel, sampleRate int, features *worldFeatures) []PhoneLevel {
	if target == nil {
		return levels
	}
	openClosures(target.Phones, features)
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

func openClosures(phones []spectralenvelope.Phone, features *worldFeatures) {
	bins := features.FFTSize/2 + 1
	reach := int(openReachMS / features.periodMS())
	for _, phone := range phones {
		first, last := phoneFrames(phone, features)
		if !phone.Open || first >= last {
			continue
		}
		from, to := max(0, first-reach), min(features.Frames, last+reach)
		levels := make([]float64, to-from)
		for frame := range levels {
			levels[frame] = math.Inf(-1)
			if at := from + frame; features.F0[at] > 0 {
				levels[frame] = 10 * math.Log10(mean(features.Spectrum[at*bins:(at+1)*bins])+1e-12)
			}
		}
		threshold := slices.Max(levels) - closureDB
		voiced := func(frame int) bool { return levels[frame-from] > threshold }
		for start := first; start < last; start++ {
			if voiced(start) {
				continue
			}
			end := start
			for end < last && !voiced(end) {
				end++
			}
			left, right := start-1, end
			for left >= from && !voiced(left) {
				left--
			}
			for right < to && !voiced(right) {
				right++
			}
			fillFrames(features, start, end, left, right, left >= from, right < to)
			start = end
		}
	}
}

func fillFrames(features *worldFeatures, start, end, left, right int, hasLeft, hasRight bool) {
	if !hasLeft && !hasRight {
		return
	}
	if !hasLeft {
		left = right
	}
	if !hasRight {
		right = left
	}
	bins := features.FFTSize/2 + 1
	for frame := start; frame < end; frame++ {
		w := 0.0
		if right > left {
			w = float64(frame-left) / float64(right-left)
		}
		features.F0[frame] = math.Exp((1-w)*math.Log(features.F0[left]) + w*math.Log(features.F0[right]))
		for bin := range bins {
			a, b := features.Spectrum[left*bins+bin], features.Spectrum[right*bins+bin]
			features.Spectrum[frame*bins+bin] = math.Exp((1-w)*math.Log(a+1e-16) + w*math.Log(b+1e-16))
			features.Aperiodicity[frame*bins+bin] = (1-w)*features.Aperiodicity[left*bins+bin] + w*features.Aperiodicity[right*bins+bin]
		}
	}
}

func mean(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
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
		limit := phone.Loudness
		if phone.Manner != spectralenvelope.Recorded {
			limit = max(limit, before[i])
		}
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
