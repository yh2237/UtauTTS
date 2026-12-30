package worldrender

import "math"

const voicingCutoffHz, voicingMarginSeconds = 1000.0, 0.01

func applyVoicingStrength(samples []float64, sampleRate int, features *worldFeatures) {
	step := max(1, sampleRate/8000)
	rate := float64(sampleRate) / float64(step)
	bins := features.FFTSize/2 + 1
	f0s := features.F0[features.First:][:len(features.Aperiodicity)/bins]
	centerOf := func(frame int) float64 { return float64(features.First+frame) * features.periodMS() / 1000 * rate }
	lowest := math.Inf(1)
	for _, f0 := range f0s {
		if f0 > 0 {
			lowest = min(lowest, f0)
		}
	}
	reach := 3*rate/lowest + voicingMarginSeconds*rate
	low := decimateLowPass(samples, sampleRate, voicingCutoffHz, step, int(centerOf(0)-reach), int(centerOf(len(f0s))+reach))
	for frame, f0 := range f0s {
		if f0 <= 0 {
			continue
		}
		center, period := centerOf(frame), rate/f0
		window := voicingWindow(period, rate)
		periodic := smoothStep(voicingStrength(low, window, center, period, 1.03), 0.6, 0.85)
		if periodic < 1 {
			periodic = max(periodic, smoothStep(voicingStrength(low, window, center, period, 1.5), 0.8, 0.95))
		}
		row := features.Aperiodicity[frame*bins : (frame+1)*bins]
		for bin, ap := range row {
			row[bin] = math.Sqrt(ap*ap*periodic + 1 - periodic)
		}
	}
}

func voicingStrength(low, window []float64, center, period, spread float64) float64 {
	best := 0.0
	for lag := int(math.Floor(period / spread)); lag <= int(math.Ceil(period*spread)); lag++ {
		start := int(math.Round(center-float64(lag)/2)) - len(window)/2
		first, last := max(0, -start), min(len(window), len(low)-lag-start)
		if first >= last {
			continue
		}
		xy, xx, yy := 0.0, 1e-20, 1e-20
		weights := window[first:last]
		left, right := low[start+first:][:len(weights)], low[start+first+lag:][:len(weights)]
		for i, weight := range weights {
			x, y := left[i], right[i]
			xy += weight * x * y
			xx += weight * x * x
			yy += weight * y * y
		}
		best = max(best, xy/math.Sqrt(xx*yy))
	}
	return best
}

func voicingWindow(period, rate float64) []float64 {
	half := int(math.Round(1.2*period + 0.006*rate))
	window := make([]float64, 2*half+1)
	for i := range window {
		window[i] = 0.5 + 0.5*math.Cos(math.Pi*float64(i-half)/float64(half+1))
	}
	return window
}

func smoothStep(value, low, high float64) float64 {
	x := min(max((value-low)/(high-low), 0), 1)
	return x * x * (3 - 2*x)
}

func decimateLowPass(samples []float64, sampleRate int, cutoffHz float64, step, from, to int) []float64 {
	half := int(2 * float64(sampleRate) / cutoffHz)
	kernel := make([]float64, 2*half+1)
	for i := range kernel {
		kernel[i] = 1
		if x := 2 * math.Pi * cutoffHz / float64(sampleRate) * float64(i-half); x != 0 {
			kernel[i] = math.Sin(x) / x
		}
		kernel[i] *= 0.5 + 0.5*math.Cos(math.Pi*float64(i-half)/float64(half+1))
	}
	result := make([]float64, (len(samples)+step-1)/step)
	for i := max(0, from); i < min(len(result), to); i++ {
		start := i*step - half
		first := max(0, -start)
		taps := kernel[first:min(len(kernel), len(samples)-start)]
		input, sum := samples[start+first:][:len(taps)], 0.0
		for k, tap := range taps {
			sum += tap * input[k]
		}
		result[i] = sum
	}
	return result
}
