package worldrender

import "math"

const voicingCutoffHz = 1000.0

func applyVoicingStrength(samples []float64, sampleRate int, features *worldFeatures) {
	step := max(1, sampleRate/8000)
	low := decimateLowPass(samples, sampleRate, voicingCutoffHz, step)
	rate := float64(sampleRate) / float64(step)
	bins := features.FFTSize/2 + 1
	var window []float64
	lastHalf := -1
	for frame, f0 := range features.F0 {
		if f0 <= 0 {
			continue
		}
		center, period := float64(frame)*features.periodMS()/1000*rate, rate/f0
		half := int(math.Round(1.2*period + 0.006*rate))
		if half != lastHalf {
			window = fillVoicingWindow(window, half)
			lastHalf = half
		}
		narrowMin, narrowMax := max(1, int(math.Floor(period/1.03))), max(1, int(math.Ceil(period*1.03)))
		narrowBest := voicingStrengthRange(low, window, center, narrowMin, narrowMax)
		periodic := smoothStep(narrowBest, 0.6, 0.85)
		if periodic < 1 {
			wideMin, wideMax := max(1, int(math.Floor(period/1.5))), max(1, int(math.Ceil(period*1.5)))
			wideBest := narrowBest
			if wideMin < narrowMin {
				wideBest = max(wideBest, voicingStrengthRange(low, window, center, wideMin, narrowMin-1))
			}
			if wideMax > narrowMax {
				wideBest = max(wideBest, voicingStrengthRange(low, window, center, narrowMax+1, wideMax))
			}
			periodic = max(periodic, smoothStep(wideBest, 0.8, 0.95))
		}
		row := features.Aperiodicity[frame*bins : (frame+1)*bins]
		for bin, ap := range row {
			row[bin] = math.Sqrt(ap*ap*periodic + 1 - periodic)
		}
	}
}

func voicingStrengthRange(low, window []float64, center float64, minLag, maxLag int) float64 {
	best := 0.0
	for lag := minLag; lag <= maxLag; lag++ {
		start := int(math.Round(center-float64(lag)/2)) - len(window)/2
		xy, xx, yy := 0.0, 1e-20, 1e-20
		for i := max(0, -start); i < min(len(window), len(low)-lag-start); i++ {
			x, y := low[start+i], low[start+i+lag]
			xy += window[i] * x * y
			xx += window[i] * x * x
			yy += window[i] * y * y
		}
		best = max(best, xy/math.Sqrt(xx*yy))
	}
	return best
}

func fillVoicingWindow(buf []float64, half int) []float64 {
	size := 2*half + 1
	if cap(buf) < size {
		buf = make([]float64, size)
	} else {
		buf = buf[:size]
	}
	for i := range buf {
		buf[i] = 0.5 + 0.5*math.Cos(math.Pi*float64(i-half)/float64(half+1))
	}
	return buf
}

func smoothStep(value, low, high float64) float64 {
	x := min(max((value-low)/(high-low), 0), 1)
	return x * x * (3 - 2*x)
}

func decimateLowPass(samples []float64, sampleRate int, cutoffHz float64, step int) []float64 {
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
	for i := range result {
		start := i*step - half
		for k := max(0, -start); k < min(len(kernel), len(samples)-start); k++ {
			result[i] += kernel[k] * samples[start+k]
		}
	}
	return result
}
