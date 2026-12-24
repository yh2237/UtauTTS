package spectralenvelope

import "math"

const (
	formantFrom, formantTo = 3, 40
	formantReach           = 16
	formantStepCost        = 1.5
	formantReachCost       = 0.02
	formantSlopeGain       = 4.0
	formantTopBand         = 110

	detailOrders  = 48
	contourOrders = 14
	contourShare  = 0.7
	smoothFrames  = 5
	maxSpreadGain = 1.5
	maxChange     = 4.6
)

type Span struct{ StartMS, EndMS float64 }

func Difference(output, target Track, keep []Span) []float64 {
	if output.Frames() == 0 || target.Frames() == 0 {
		return nil
	}
	loudness, targetLoudness := Loudness(output.LevelDB), Loudness(target.LevelDB)
	target = target.sampled(output.Frames(), output.FrameMS)
	weights := matchWeights(output, target, loudness, targetLoudness, keep)

	detail := lifted(output.Envelope, 1, detailOrders)
	difference := shiftFormants(output, target, detail, weights)
	addContour(difference, output, target, weights)
	restoreSpread(difference, detail, output, loudness, weights)
	limitChange(difference, output)
	return difference
}

func matchWeights(output, target Track, outputDB, targetDB float64, keep []Span) []float64 {
	weights := make([]float64, output.Frames())
	for frame := range weights {
		if output.Voiced[frame] != target.Voiced[frame] {
			continue
		}
		level, wanted := output.LevelDB[frame]-outputDB, target.LevelDB[frame]-targetDB
		weights[frame] = ramp(level, -45, -35) * ramp(wanted, -40, -30) * ramp(-math.Abs(level-wanted), -20, -12)
	}
	for _, span := range keep {
		first, last := int(math.Round(span.StartMS/output.FrameMS)), int(math.Round(span.EndMS/output.FrameMS))
		for frame := max(0, first); frame < min(len(weights), last); frame++ {
			weights[frame] = 0
		}
	}
	return smoothed(weights, 1, smoothFrames)
}

func shiftFormants(output, target Track, detail, weights []float64) []float64 {
	source := formantShape(output)
	wanted := formantShape(target)
	shifts := make([]float64, len(detail))
	for frame, weight := range weights {
		if weight > 0 {
			at := frame * Bands
			warpFrequency(shifts[at:at+Bands], source[at:at+Bands], wanted[at:at+Bands])
		}
	}
	shifts = smoothed(shifts, Bands, smoothFrames)
	difference := make([]float64, len(detail))
	for frame, weight := range weights {
		row := detail[frame*Bands : (frame+1)*Bands]
		for band := range row {
			position := min(max(0, float64(band)+shifts[frame*Bands+band]*weight), Bands-1)
			left := min(int(position), Bands-2)
			difference[frame*Bands+band] = lerp(row[left], row[left+1], position-float64(left)) - row[band]
		}
	}
	return difference
}

func formantShape(track Track) []float64 {
	shape := smoothed(lifted(track.Envelope, formantFrom, formantTo), Bands, 3)
	for start := 0; start < len(shape); start += Bands {
		row := shape[start : start+Bands]
		mean, square := 0.0, 0.0
		for _, v := range row[4:formantTopBand] {
			mean += v
			square += v * v
		}
		count := float64(formantTopBand - 4)
		deviation := math.Sqrt(max(0, square/count-mean*mean/count/count)) + 1e-6
		for band := range row {
			row[band] /= deviation
		}
	}
	return shape
}

func warpFrequency(shift, source, wanted []float64) {
	const width = 2*formantReach + 1
	sourceSlope, wantedSlope := slope(source), slope(wanted)
	var costs [Bands][width]float64
	var from [Bands][width]int
	for band := range Bands {
		for k := range width {
			offset := k - formantReach
			cost := 1e9
			if at := band + offset; at >= 0 && at < Bands {
				value, rise := source[at]-wanted[band], sourceSlope[at]-wantedSlope[band]
				cost = value*value + rise*rise + formantReachCost*float64(offset*offset)
			}
			if band == 0 {
				costs[band][k] = cost + 1e3*math.Abs(float64(offset))
				continue
			}
			best := math.Inf(1)
			for q := max(0, k-1); q <= min(width-1, k+1); q++ {
				v := costs[band-1][q]
				if q != k {
					v += formantStepCost
				}
				if v < best {
					best, from[band][k] = v, q
				}
			}
			costs[band][k] = cost + best
		}
	}
	best := 0
	for k, cost := range costs[Bands-1] {
		if cost < costs[Bands-1][best] {
			best = k
		}
	}
	for band := Bands - 1; band >= 0; band-- {
		shift[band] = float64(best - formantReach)
		best = from[band][best]
	}
}

func slope(row []float64) [Bands]float64 {
	var result [Bands]float64
	for band := range result {
		left, right := max(0, band-1), min(Bands-1, band+1)
		result[band] = formantSlopeGain * (row[right] - row[left]) / float64(right-left)
	}
	return result
}

func addContour(difference []float64, output, target Track, weights []float64) {
	remaining := make([]float64, len(difference))
	for i := range remaining {
		remaining[i] = target.Envelope[i] - output.Envelope[i] - difference[i]
	}
	remaining = smoothed(lifted(remaining, 1, contourOrders), Bands, smoothFrames)
	for i, v := range remaining {
		difference[i] += contourShare * weights[i/Bands] * v
	}
}

func restoreSpread(difference, detail []float64, output Track, loudness float64, weights []float64) {
	frames := output.Frames()
	const orders = detailOrders - 1
	var before, after [orders][2]float64
	changed := make([]float64, frames*orders)
	var original [orders]float64
	count := 0.0
	add := func(sums *[orders][2]float64, coefficients []float64) {
		for order, v := range coefficients {
			sums[order][0] += v
			sums[order][1] += v * v
		}
	}
	for frame := range frames {
		cepstrumInto(original[:], detail[frame*Bands:(frame+1)*Bands], 1)
		row := changed[frame*orders : (frame+1)*orders]
		cepstrumInto(row, difference[frame*Bands:(frame+1)*Bands], 1)
		for order := range original {
			row[order] += original[order]
		}
		if output.Voiced[frame] && output.LevelDB[frame]-loudness > -25 {
			count++
			add(&before, original[:])
			add(&after, row)
		}
	}
	if count == 0 {
		return
	}
	deviation := func(sums [2]float64) float64 {
		mean := sums[0] / count
		return math.Sqrt(max(0, sums[1]/count-mean*mean))
	}
	var gains [orders]float64
	for order := range gains {
		gains[order] = min(max(1, deviation(before[order])/(deviation(after[order])+1e-9)), maxSpreadGain) - 1
	}
	for frame, weight := range weights {
		if weight == 0 {
			continue
		}
		row := changed[frame*orders : (frame+1)*orders]
		for order := range gains {
			row[order] = (row[order] - after[order][0]/count) * gains[order] * weight
		}
		addCosines(difference[frame*Bands:(frame+1)*Bands], row, 1)
	}
}

func limitChange(difference []float64, output Track) {
	limits := make([]float64, len(difference))
	for i := range limits {
		limits[i] = 12
		if output.Voiced[i/Bands] {
			hz := bandHz()[i%Bands]
			limits[i] -= 7*ramp(hz, 2500, 4500) + 2*ramp(hz, 6000, 9000)
		}
	}
	limits = smoothed(limits, Bands, 3)
	changed := make([]float64, Bands)
	for frame := range output.Frames() {
		row, source := difference[frame*Bands:(frame+1)*Bands], output.Row(frame)
		for band := range changed {
			changed[band] = source[band] + row[band]
		}
		gain := (levelDB(source) - levelDB(changed)) * perDB
		for band := range row {
			row[band] = min(max(-maxChange, min(row[band]+gain, limits[frame*Bands+band]*perDB)), maxChange)
		}
	}
}
