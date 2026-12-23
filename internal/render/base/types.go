package base

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

// PitchCurveはフレームごとのセント単位の音高カーブ。
type PitchCurve struct {
	FrameMS float64   `json:"frame_ms"`
	Cents   []float64 `json:"cents"`
}

// 範囲外の時刻(ms)は端の値を使う。
func (curve *PitchCurve) CentsAt(timeMS float64) float64 {
	if curve == nil || curve.FrameMS <= 0 || len(curve.Cents) == 0 {
		return 0
	}
	position := math.Max(0, timeMS) / curve.FrameMS
	left := int(math.Floor(position))
	if left >= len(curve.Cents)-1 {
		return curve.Cents[len(curve.Cents)-1]
	}
	progress := position - float64(left)
	return curve.Cents[left]*(1-progress) + curve.Cents[left+1]*progress
}

// PitchDetailはStartMSから10msごとに音高へ足すセント値。StartMSはPlan基準。
type PitchDetail struct {
	StartMS float64
	Cents   []float64
}

func (detail PitchDetail) applyTo(track F0Track) {
	for index, cents := range detail.Cents {
		timeMS := detail.StartMS + float64(index)*10
		frame := int(math.Round((timeMS - track.StartMS) / track.FrameMS))
		if frame >= 0 && frame < len(track.Hz) && track.Hz[frame] > 0 {
			track.Hz[frame] *= math.Pow(2, cents/1200)
		}
	}
}

// F0Trackは有声判定前の目標F0。StartMSはPlan基準で負値は文頭余白を表す。0は無声。
type F0Track struct {
	StartMS float64   `json:"start_ms"`
	FrameMS float64   `json:"frame_ms"`
	Hz      []float64 `json:"hz"`
}

type EffectiveTiming struct {
	PreutteranceMS     float64
	ConsonantMS        float64
	OverlapMS          float64
	Scale              float64
	CVApplied          bool
	CVWarnings         []string
	StretchAdapted     bool
	StretchLimitReason string
}

type RenderedUnit struct {
	Index int
	Unit  plan.Unit
}

type EnvelopePoint = worldrender.EnvelopePoint

type OpenUtauPhoneTiming struct {
	Preutter    float64
	Overlap     float64
	TailIntrude float64
	TailOverlap float64
	Overlapped  bool
	CodaLimited bool
}

func (t OpenUtauPhoneTiming) DurationCorrection() float64 {
	return t.Preutter - t.TailIntrude + t.TailOverlap
}
