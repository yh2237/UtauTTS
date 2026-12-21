package tts

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/render"
)

type prosodicBoundaryKind int

const (
	prosodicBoundaryNone prosodicBoundaryKind = iota
	prosodicBoundaryFall                      // L-L% (declarative / wh-question)
	prosodicBoundaryRise                      // H-H% (yes/no question)
	prosodicBoundaryContinuation              // L-H% (non-final phrase / comma)
	prosodicBoundaryExclaim                   // H-L% (exclamation)
)

type prosodicAccent struct {
	CenterMS float64
	AmpCents float64
	SigmaMS  float64
}

type prosodicMicroEvent struct {
	StartMS  float64
	AmpCents float64
	DecayMS  float64
}

type prosodicPhrase struct {
	StartMS        float64
	EndMS          float64
	DeclStartCents float64
	DeclEndCents   float64
	Accents        []prosodicAccent
	MicroEvents    []prosodicMicroEvent
	BoundaryKind   prosodicBoundaryKind
	BoundaryStart  float64
	BoundaryDelta  float64
}

func synthesizeProsodicContour(phrases []prosodicPhrase, durationMS float64) *render.PitchCurve {
	const frameMS = 10.0
	if len(phrases) == 0 || durationMS <= 0 {
		return nil
	}
	nFrames := int(math.Ceil(durationMS/frameMS)) + 1
	if nFrames < 2 {
		return nil
	}
	cents := make([]float64, nFrames)
	written := make([]bool, nFrames)

	for _, ph := range phrases {
		phDur := math.Max(1.0, ph.EndMS-ph.StartMS)
		boundSpan := math.Max(1.0, ph.EndMS-ph.BoundaryStart)

		fStart := int(math.Floor(ph.StartMS / frameMS))
		fEnd := int(math.Ceil(ph.EndMS / frameMS))
		if fStart < 0 {
			fStart = 0
		}
		if fEnd >= nFrames {
			fEnd = nFrames - 1
		}

		for fi := fStart; fi <= fEnd; fi++ {
			tm := float64(fi) * frameMS
			u := math.Max(0.0, math.Min(1.0, (tm-ph.StartMS)/phDur))
			val := ph.DeclStartCents + (ph.DeclEndCents-ph.DeclStartCents)*u

			for _, acc := range ph.Accents {
				if acc.SigmaMS <= 0 {
					continue
				}
				d := (tm - acc.CenterMS) / acc.SigmaMS
				val += acc.AmpCents * math.Exp(-0.5*d*d)
			}

			for _, me := range ph.MicroEvents {
				dt := tm - me.StartMS
				if dt >= 0 && dt < me.DecayMS*4 && me.DecayMS > 0 {
					val += me.AmpCents * math.Exp(-dt/me.DecayMS)
				}
			}

			if ph.BoundaryKind != prosodicBoundaryNone && tm >= ph.BoundaryStart {
				bu := math.Max(0.0, math.Min(1.0, (tm-ph.BoundaryStart)/boundSpan))
				w := 0.5 * (1.0 - math.Cos(math.Pi*bu))
				val += ph.BoundaryDelta * w
			}

			cents[fi] = val
			written[fi] = true
		}
	}

	lastVal := 0.0
	hasVal := false
	for fi := 0; fi < nFrames; fi++ {
		if written[fi] {
			lastVal = cents[fi]
			hasVal = true
		} else if hasVal {
			cents[fi] = lastVal
		}
	}
	return &render.PitchCurve{FrameMS: frameMS, Cents: cents}
}
