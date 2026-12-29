package base

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
)

func OpenUtauPhoneTimingsWithCoda(units []plan.Unit, cvvcTiming string, protectCoda bool) ([]OpenUtauPhoneTiming, float64) {
	result := make([]OpenUtauPhoneTiming, len(units))
	previous := -1
	first := -1
	for index, unit := range units {
		if unit.Silent {
			continue
		}
		if first < 0 && (unit.Role != "transition" || index+1 < len(units) && units[index+1].Join != nil) {
			first = index
		}
		autoPreutter := unit.PreutteranceMS
		autoOverlap := unit.OverlapMS
		adjacent := false
		codaLimited := false
		if join := unit.Join; join != nil && previous >= 0 {
			adjacent = true
			autoPreutter = math.Min(autoPreutter, unit.NoteStartMS-join.AtMS+join.WidthMS/2)
			autoOverlap = join.WidthMS
		} else if previous >= 0 {
			previousUnit := units[previous]
			const adjacentGapEpsilonMS = 1e-3
			gapMS := unit.NoteStartMS - (previousUnit.NoteStartMS + previousUnit.DurationMS)
			previousDuration := previousUnit.DurationMS
			maxPreutter := autoPreutter
			if gapMS <= adjacentGapEpsilonMS {
				adjacent = true
				if autoOverlap > 0 && autoPreutter-autoOverlap > previousDuration*0.5 {
					maxPreutter = previousDuration * 0.5 / (autoPreutter - autoOverlap) * autoPreutter
				} else if autoOverlap <= 0 {
					maxPreutter = math.Min(maxPreutter, previousDuration*0.9)
				}
				maxPreutter = math.Min(maxPreutter, previousDuration)
				if result[previous].Preutter < 5 {
					maxPreutter = math.Min(maxPreutter, previousDuration+result[previous].Preutter-5)
				}
			} else if gapMS < autoPreutter {
				maxPreutter = gapMS
			}
			if autoPreutter > maxPreutter && autoPreutter > 0 {
				ratio := maxPreutter / autoPreutter
				autoPreutter = maxPreutter
				autoOverlap *= ratio
			}
			if autoOverlap < 0 {
				autoOverlap = math.Max(autoOverlap, math.Min(0, 35-previousDuration+autoPreutter))
			}
			ownReleaseEnding := unit.Role == "ending" && len(unit.CodaPhones) == 0 && unit.ParentPosition == previousUnit.Position
			if protectCoda && adjacent && len(previousUnit.CodaPhones) > 0 && !ownReleaseEnding {
				autoPreutter, autoOverlap, codaLimited = CodaBoundaryOverlapMS(previousDuration, autoPreutter, autoOverlap)
			}
		}
		autoPreutter = math.Max(0, autoPreutter)
		result[index].Preutter = autoPreutter
		result[index].Overlap = autoOverlap
		result[index].Overlapped = previous >= 0 && adjacent && autoOverlap > 0
		result[index].CodaLimited = codaLimited
		if previous >= 0 {
			if adjacent {
				result[previous].TailIntrude = math.Max(result[previous].TailIntrude, math.Max(autoPreutter, autoPreutter-autoOverlap))
				result[previous].TailOverlap = math.Max(result[previous].TailOverlap, math.Max(autoOverlap, 0))
			}
		}
		if unit.Role != "transition" || cvvcTiming == CVVCTimingSequential {
			previous = index
		}
	}
	phraseStart := 0.0
	if first >= 0 {
		phraseStart = units[first].NoteStartMS - result[first].Preutter
	}
	return result, phraseStart
}

func OpenUtauEnvelopeFromTiming(unit plan.Unit, timing OpenUtauPhoneTiming) []EnvelopePoint {
	fadeIn := 5.0
	if timing.Overlapped {
		fadeIn = timing.Overlap
	}
	fadeOut := 35.0
	if timing.TailOverlap > 0 {
		fadeOut = timing.TailOverlap
	}
	p0 := -timing.Preutter
	p1 := math.Max(p0+5, p0+fadeIn)
	p2 := math.Max(0, p1)
	p4 := unit.DurationMS - timing.TailIntrude + timing.TailOverlap
	p3 := math.Max(p2, p4-fadeOut)
	return []EnvelopePoint{
		{XMS: p0, Y: 0}, {XMS: p1, Y: 1}, {XMS: p2, Y: 1},
		{XMS: p3, Y: 1}, {XMS: p4, Y: 0},
	}
}

func CVVCPreBoundaryEnvelope(points []EnvelopePoint, timing OpenUtauPhoneTiming) []EnvelopePoint {
	if len(points) != 5 {
		return points
	}
	result := append([]EnvelopePoint(nil), points...)
	if result[1].XMS > 0 {
		result[1].XMS = 0
	}
	fadeOut := math.Max(5, timing.TailOverlap)
	fadeStart := math.Min(0, math.Max(result[1].XMS, -fadeOut))
	result[2].XMS = fadeStart
	result[3].XMS = fadeStart
	result[4].XMS = 0
	return result
}
