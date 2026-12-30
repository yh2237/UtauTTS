package worldrender

import (
	"math"
	"slices"
)

const (
	phoneLevelStrength = 0.8
	phoneLevelLimitDB  = 12.0
	phoneLevelWindowMS = 30.0
	phoneLevelSmoothMS = 20
	phoneLevelFloorDB  = -70.0
	phoneLevelGapDB    = 20.0
)

type PhoneLevel struct {
	StartMS, EndMS        float64
	LevelDB               float64
	Volume                float64
	Vowel, Stop, Sonorant bool
}

func levelPhones(wave []float64, sampleRate int, phones []PhoneLevel) {
	if len(phones) == 0 || len(wave) == 0 || sampleRate <= 0 {
		return
	}
	energy := make([]float64, len(wave)+1)
	for i, v := range wave {
		energy[i+1] = energy[i] + v*v
	}
	curve, volumes := phoneLevelCurve(phones, float64(len(wave))*1000/float64(sampleRate), func(startMS, endMS float64) float64 {
		first := min(max(0, int(startMS*float64(sampleRate)/1000)), len(wave)-1)
		last := min(max(first+1, int(endMS*float64(sampleRate)/1000)), len(wave))
		return 10 * math.Log10((energy[last]-energy[first])/float64(last-first)+1e-12)
	})
	if curve == nil {
		return
	}
	total, leveled := 0.0, 0.0
	for i := range wave {
		position := float64(i) * 1000 / float64(sampleRate)
		left := min(int(position), len(curve)-2)
		sample := wave[i] / volumes[left]
		total += sample * sample
		gain := math.Pow(10, lerp(curve[left], curve[left+1], position-float64(left))/20)
		wave[i] *= gain
		leveled += sample * sample * gain * gain
	}
	if leveled <= 0 {
		return
	}
	scale := math.Sqrt(total / leveled)
	for i := range wave {
		wave[i] *= scale
	}
}

func phoneLevelCurve(phones []PhoneLevel, durationMS float64, levelDB func(startMS, endMS float64) float64) (curve, volumes []float64) {
	measured := make([]float64, len(phones))
	var vowels []float64
	for i, phone := range phones {
		measured[i] = math.Inf(-1)
		if phone.Stop {
			for start := phone.StartMS - 5; start+5 <= phone.EndMS; start += 5 {
				measured[i] = max(measured[i], levelDB(start, start+10))
			}
		} else {
			margin := (phone.EndMS - phone.StartMS) * 0.2
			measured[i] = levelDB(phone.StartMS+margin, phone.EndMS-margin)
		}
		if phone.Volume > 0 && measured[i] >= phoneLevelFloorDB && phone.Vowel {
			vowels = append(vowels, phone.gainDB(measured[i], 0))
		}
	}
	if len(vowels) == 0 {
		return nil, nil
	}
	slices.Sort(vowels)
	reference := vowels[len(vowels)/2]

	curve = make([]float64, int(durationMS)+2)
	volumes = slices.Repeat([]float64{1}, len(curve))
	end := -1
	for i, phone := range phones {
		first, last := max(0, int(math.Round(phone.StartMS))), min(len(curve), int(math.Round(phone.EndMS)))
		if phone.Volume <= 0 || measured[i] < phoneLevelFloorDB || first >= last {
			continue
		}
		for ms := first; ms < last; ms++ {
			volumes[ms] = phone.Volume
		}
		gains := curve[first:last]
		for k := range gains {
			gains[k] = phone.gainDB(measured[i], reference)
		}
		if phone.Sonorant {
			phone.levelWithin(gains, measured[i], reference, levelDB)
		}
		if end > 0 && first > end && first-end < 2*phoneLevelSmoothMS {
			from := curve[end-1]
			for ms := end; ms < first; ms++ {
				curve[ms] = from + (gains[0]-from)*float64(ms-end+1)/float64(first-end+1)
			}
		}
		end = max(end, last)
	}
	return smoothPhoneLevels(curve), volumes
}

func (phone PhoneLevel) gainDB(measuredDB, referenceDB float64) float64 {
	gain := phone.LevelDB - (measuredDB - 20*math.Log10(phone.Volume)) - referenceDB
	return min(max(gain*phoneLevelStrength, -phoneLevelLimitDB), phoneLevelLimitDB)
}

func (phone PhoneLevel) levelWithin(gains []float64, measuredDB, referenceDB float64, levelDB func(startMS, endMS float64) float64) {
	first, last := -1, -1
	for k := range gains {
		center := phone.StartMS + float64(k)
		level := levelDB(max(phone.StartMS, center-phoneLevelWindowMS/2), min(phone.EndMS, center+phoneLevelWindowMS/2))
		if level < measuredDB-phoneLevelGapDB {
			if last >= 0 {
				gains[k] = gains[last]
			}
			continue
		}
		gains[k] = phone.gainDB(level, referenceDB)
		if last = k; first < 0 {
			first = k
		}
	}
	for k := range max(0, first) {
		gains[k] = gains[first]
	}
}

func smoothPhoneLevels(curve []float64) []float64 {
	var weights [2*phoneLevelSmoothMS - 1]float64
	total := 0.0
	for i := range weights {
		weights[i] = 0.5 + 0.5*math.Cos(math.Pi*float64(i-phoneLevelSmoothMS+1)/phoneLevelSmoothMS)
		total += weights[i]
	}
	result := make([]float64, len(curve))
	for i := range curve {
		sum := 0.0
		for k, weight := range weights {
			sum += weight * curve[min(max(0, i+k-phoneLevelSmoothMS+1), len(curve)-1)]
		}
		result[i] = sum / total
	}
	return result
}
