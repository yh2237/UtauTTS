package spectralenvelope

import "math"

const (
	replacedOrders        = 24
	voicelessStopShare    = 0.5
	raiseLimitDB          = 12.0
	affricateRaiseLimitDB = 30.0
	lowerLimitDB          = 30.0
	silentClosureDB       = -50.0
	audibleClosureDB      = -38.0

	shapedFrames    = 4
	fricativeMargin = 0.3
	voicelessEdgeDB = 1.0
	voicedEdgeDB    = 6.0
	closureDepth    = 1.6
)

func shapeConsonants(target, output Track, offsetDB float64, phones []Phone) {
	for _, phone := range phones {
		first, last := target.span(phone.StartMS, phone.EndMS)
		if last-first < shapedFrames {
			continue
		}
		levels := target.LevelDB[first:last]
		switch phone.Manner {
		case Affricate:
			deepenClosure(levels)
			limitClosing(levels, output.LevelDB[first:last], offsetDB)
		case Fricative:
			edge := voicelessEdgeDB
			if phone.Voiced {
				edge = voicedEdgeDB
			}
			limitEdges(levels, edge)
		}
	}
}

func deepenClosure(levels []float64) {
	peak := len(levels)/4 + 1
	for frame := peak; frame < len(levels); frame++ {
		if levels[frame] > levels[peak] {
			peak = frame
		}
	}
	for frame, level := range levels[:peak] {
		levels[frame] -= (closureDepth - 1) * max(0, levels[peak]-level)
	}
}

func limitClosing(levels, recorded []float64, offsetDB float64) {
	closed := 0
	for frame := range len(levels) * 2 / 3 {
		if levels[frame] < levels[closed] {
			closed = frame
		}
	}
	for frame := range closed + 1 {
		levels[frame] = min(levels[frame], recorded[frame]+offsetDB)
	}
}

func limitEdges(levels []float64, edgeDB float64) {
	margin := max(1, int(math.Round(float64(len(levels))*fricativeMargin)))
	if len(levels) <= 2*margin {
		return
	}
	middle, power := levels[margin:len(levels)-margin], 0.0
	for _, level := range middle {
		power += math.Pow(10, level/10)
	}
	limit := 10*math.Log10(power/float64(len(middle))) + edgeDB
	for frame := range levels {
		levels[frame] = min(levels[frame], limit)
	}
}

func replacedShare(phone Phone) float64 {
	switch phone.Manner {
	case Approximant, Fricative, Affricate:
		return 1
	case Stop:
		if phone.Voiced {
			return 1
		}
		return voicelessStopShare
	}
	return 0
}

func replaceConsonants(difference []float64, output, target Track, offsetDB, speechDB float64, goal Target) {
	phoneAt := output.phoneAt(goal.Phones)
	shares, followed := make([]float64, len(phoneAt)), make([]float64, len(phoneAt))
	for frame, phone := range phoneAt {
		shares[frame] = replacedShare(phone)
		if phone.Manner != 0 && phone.Manner != Recorded {
			followed[frame] = 1
		}
	}
	shares, followed = smoothed(shares, 1, 3), smoothed(followed, 1, 3)
	remaining, changed := make([]float64, Bands), make([]float64, Bands)
	for frame, phone := range phoneAt {
		row, source, wanted := difference[frame*Bands:(frame+1)*Bands], output.Row(frame), target.Row(frame)
		gain := 0.0
		if shares[frame] > 0 {
			for band := range row {
				remaining[band] = wanted[band] - source[band] - row[band]
			}
			low := Cepstrum(remaining, 1, replacedOrders)
			for order := range low {
				low[order] *= shares[frame]
			}
			addCosines(row, low, 1)
			for band := range row {
				changed[band] = source[band] + row[band]
			}
			gain = levelDB(source) - levelDB(changed)
		}
		raise := raiseLimitDB
		if phone.Manner == Affricate {
			raise = affricateRaiseLimitDB
		}
		if goal.Approximate && (phone.Manner == Stop || phone.Manner == Affricate) {
			raise *= ramp(output.LevelDB[frame]-speechDB, silentClosureDB, audibleClosureDB)
		}
		gain += followed[frame] * min(max(target.LevelDB[frame]-offsetDB-output.LevelDB[frame], -lowerLimitDB), raise)
		for band := range row {
			row[band] += gain * perDB
		}
	}
}
