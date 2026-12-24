package spectralenvelope

import (
	"math"
	"sync"
)

const loudnessExponent = 0.3

func LoudnessDB(ratio float64) float64 { return 10 * math.Log10(ratio) / loudnessExponent }

func (t Track) PhoneLoudness(phones []Phone) []float64 {
	loudness := make([]float64, t.Frames())
	for frame := range loudness {
		loudness[frame] = t.loudness(frame)
	}
	loudness = smoothed(loudness, 1, smoothFrames)
	total, count := 0.0, 0.0
	for frame, phone := range t.phoneAt(phones) {
		if phone.Manner == Vowel {
			total += loudness[frame]
			count++
		}
	}
	result := make([]float64, len(phones))
	if total == 0 {
		return result
	}
	for i, phone := range phones {
		length := phone.EndMS - phone.StartMS
		first, last := t.span(phone.StartMS+0.2*length, phone.EndMS-0.1*length)
		for frame := first; frame < min(max(last, first+1), len(loudness)); frame++ {
			result[i] = max(result[i], loudness[frame]*count/total)
		}
	}
	return result
}

func (t Track) loudness(frame int) float64 {
	row, weights, channels := t.Row(frame), audibility(), auditoryChannels()
	gain := (t.LevelDB[frame] - levelDB(row)) * perDB
	sum, power := 0.0, 0.0
	for band, v := range row {
		power += math.Exp(v + gain + weights[band])
		if band == Bands-1 || channels[band+1] != channels[band] {
			sum += math.Pow(power, loudnessExponent)
			power = 0
		}
	}
	return sum
}

var auditoryChannels = sync.OnceValue(func() *[Bands]int {
	result := new([Bands]int)
	for band, hz := range bandHz() {
		result[band] = max(2, int(21.4*math.Log10(1+0.00437*hz)))
	}
	return result
})

var audibility = sync.OnceValue(func() *[Bands]float64 {
	hz, result := bandHz(), new([Bands]float64)
	for band := range result {
		khz := max(hz[band], 20) / 1000
		threshold := 3.64*math.Pow(khz, -0.8) - 6.5*math.Exp(-0.6*(khz-3.3)*(khz-3.3)) + 1e-3*math.Pow(khz, 4)
		width := hz[min(band+1, Bands-1)] - hz[max(band-1, 0)]
		result[band] = max(-threshold, -60)*perDB + math.Log(width)
	}
	return result
})
