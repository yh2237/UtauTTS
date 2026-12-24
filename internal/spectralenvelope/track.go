package spectralenvelope

import (
	"math"
	"slices"
	"sync"
)

const Bands = 128

const (
	topHz      = 20000.0
	powerFloor = 1e-12
	perDB      = math.Ln10 / 10
)

type Track struct {
	FrameMS  float64
	Envelope []float64
	LevelDB  []float64
	Voiced   []bool
}

func NewTrack(spectrum, f0 []float64, fftSize, sampleRate int, frameMS float64) Track {
	bins := fftSize/2 + 1
	frames := min(len(f0), len(spectrum)/bins)
	track := newTrack(frames, frameMS)
	for frame := range frames {
		source, row := spectrum[frame*bins:(frame+1)*bins], track.Row(frame)
		for band, hz := range bandHz() {
			position := min(hz*float64(fftSize)/float64(sampleRate), float64(bins-1))
			left := min(int(position), bins-2)
			row[band] = lerp(math.Log(source[left]+powerFloor), math.Log(source[left+1]+powerFloor), position-float64(left))
		}
		track.LevelDB[frame] = levelDB(row)
		track.Voiced[frame] = f0[frame] > 0
	}
	return track
}

func FromCepstrum(coefficients, levelsDB []float64, voiced []bool, frameMS float64) Track {
	track := newTrack(len(levelsDB), frameMS)
	orders := len(coefficients) / max(1, len(levelsDB))
	for frame, level := range levelsDB {
		row := track.Row(frame)
		addCosines(row, coefficients[frame*orders:(frame+1)*orders], 1)
		offset := (level - levelDB(row)) * perDB
		for band := range row {
			row[band] += offset
		}
		track.LevelDB[frame], track.Voiced[frame] = level, voiced[frame]
	}
	return track
}

func Apply(spectrum, aperiodicity, f0, difference []float64, fftSize, sampleRate int) {
	if fftSize <= 0 || sampleRate <= 0 {
		return
	}
	bins := fftSize/2 + 1
	frames := min(len(difference)/Bands, len(spectrum)/bins, len(aperiodicity)/bins, len(f0))
	if frames <= 0 {
		return
	}
	hz := bandHz()
	lefts, fractions := make([]int, bins), make([]float64, bins)
	band := 0
	for bin := range bins {
		at := float64(bin) * float64(sampleRate) / float64(fftSize)
		for band < Bands-2 && hz[band+1] <= at {
			band++
		}
		lefts[bin], fractions[bin] = band, min((at-hz[band])/(hz[band+1]-hz[band]), 1)
	}
	for frame := range frames {
		row := difference[frame*Bands : (frame+1)*Bands]
		if !slices.ContainsFunc(row, func(v float64) bool { return v != 0 }) {
			continue
		}
		target, noise := spectrum[frame*bins:(frame+1)*bins], aperiodicity[frame*bins:(frame+1)*bins]
		for bin := range target {
			left := lefts[bin]
			change := lerp(row[left], row[left+1], fractions[bin])
			if f0[frame] <= 0 || change <= 0 {
				target[bin] *= math.Exp(change)
				continue
			}
			breath := noise[bin] * noise[bin]
			harmonic := (1 - breath) * math.Exp(change)
			breath *= math.Exp(change * breath)
			target[bin] *= harmonic + breath
			noise[bin] = math.Sqrt(breath / (harmonic + breath))
		}
	}
}

func newTrack(frames int, frameMS float64) Track {
	return Track{FrameMS: frameMS, Envelope: make([]float64, frames*Bands), LevelDB: make([]float64, frames), Voiced: make([]bool, frames)}
}

func (t Track) Frames() int { return len(t.Voiced) }

func (t Track) Row(frame int) []float64 { return t.Envelope[frame*Bands : (frame+1)*Bands] }

func (t Track) sampled(frames int, frameMS float64) Track {
	result := newTrack(frames, frameMS)
	for frame := range frames {
		source := min(int(math.Round(float64(frame)*frameMS/t.FrameMS)), t.Frames()-1)
		copy(result.Row(frame), t.Row(source))
		result.LevelDB[frame], result.Voiced[frame] = t.LevelDB[source], t.Voiced[source]
	}
	return result
}

func Loudness(levelsDB []float64) float64 {
	values := slices.Sorted(slices.Values(levelsDB))
	position := 0.95 * float64(len(values)-1)
	left := int(position)
	return lerp(values[left], values[min(left+1, len(values)-1)], position-float64(left))
}

func levelDB(row []float64) float64 {
	sum := 0.0
	for _, v := range row {
		sum += math.Exp(v)
	}
	return 10 * math.Log10(sum/float64(len(row)))
}

var bandHz = sync.OnceValue(func() *[Bands]float64 {
	mel := func(hz float64) float64 { return 2595 * math.Log10(1+hz/700) }
	result := new([Bands]float64)
	for band := range result {
		result[band] = 700 * (math.Pow(10, mel(topHz)*float64(band)/(Bands-1)/2595) - 1)
	}
	return result
})

var cosines = sync.OnceValue(func() *[Bands][Bands]float64 {
	result := new([Bands][Bands]float64)
	for order := range result {
		scale := math.Sqrt(2.0 / Bands)
		if order == 0 {
			scale = math.Sqrt(1.0 / Bands)
		}
		for band := range result[order] {
			result[order][band] = scale * math.Cos(math.Pi*float64(order)*(float64(band)+0.5)/Bands)
		}
	}
	return result
})

func Cepstrum(row []float64, from, to int) []float64 {
	result := make([]float64, to-from)
	cepstrumInto(result, row, from)
	return result
}

func cepstrumInto(dst, row []float64, from int) {
	clear(dst)
	for order := range dst {
		basis := &cosines()[from+order]
		sum := 0.0
		for band, v := range row {
			sum += v * basis[band]
		}
		dst[order] = sum
	}
}

func addCosines(row, coefficients []float64, from int) {
	for order, coefficient := range coefficients {
		basis := &cosines()[from+order]
		for band := range row {
			row[band] += coefficient * basis[band]
		}
	}
}

func lifted(envelope []float64, from, to int) []float64 {
	result := make([]float64, len(envelope))
	scratch := make([]float64, to-from)
	for start := 0; start < len(envelope); start += Bands {
		cepstrumInto(scratch, envelope[start:start+Bands], from)
		addCosines(result[start:start+Bands], scratch, from)
	}
	return result
}

func smoothed(values []float64, width, window int) []float64 {
	frames := len(values) / width
	weights := make([]float64, window)
	total := 0.0
	for i := range weights {
		weights[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i+1)/float64(window+1))
		total += weights[i]
	}
	result := make([]float64, len(values))
	for frame := range frames {
		row := result[frame*width : (frame+1)*width]
		for i, weight := range weights {
			source := min(max(0, frame+i-window/2), frames-1)
			for k, v := range values[source*width : (source+1)*width] {
				row[k] += v * weight / total
			}
		}
	}
	return result
}

func lerp(left, right, fraction float64) float64 { return left + (right-left)*fraction }

func ramp(value, from, to float64) float64 { return min(max(0, (value-from)/(to-from)), 1) }
