package world

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

type unitFlagSpan struct {
	startMS   float64
	endMS     float64
	overlapMS float64
	flags     worldrender.FrameFlags
}

func buildWorldFrameFlags(synthesisPlan *plan.Plan, utteranceFlags string, leadingMS float64, frameCount int) []worldrender.FrameFlags {
	if synthesisPlan == nil || frameCount <= 0 {
		return nil
	}
	descriptors := flags.WorldDescriptors()
	spans := make([]unitFlagSpan, 0, len(synthesisPlan.Units))
	allNeutral := true
	allSame := true
	for i := range synthesisPlan.Units {
		unit := &synthesisPlan.Units[i]
		if unit.Silent {
			continue
		}
		effective := unit.EffectiveFlags
		if effective == "" && (utteranceFlags != "" || unit.Flags != "") {
			effective = flags.MergeWithDescriptors(descriptors, utteranceFlags, unit.Flags)
		}
		ff := flags.ParseWorldFrames(flags.ParseWithDescriptors(effective, descriptors))
		if !ff.IsNeutral() {
			allNeutral = false
		}
		if len(spans) > 0 && ff != spans[0].flags {
			allSame = false
		}
		spans = append(spans, unitFlagSpan{
			startMS:   unit.NoteStartMS - unit.EffectivePreutteranceMS,
			endMS:     unit.NoteStartMS + unit.DurationMS,
			overlapMS: math.Max(0, unit.EffectiveOverlapMS),
			flags:     ff,
		})
	}
	if allNeutral || len(spans) == 0 {
		return nil
	}
	if allSame {
		return []worldrender.FrameFlags{spans[0].flags}
	}
	result := make([]worldrender.FrameFlags, frameCount)
	curveStartMS := -leadingMS
	for frame := 0; frame < frameCount; frame++ {
		timeMS := curveStartMS + float64(frame)*worldFrameMS
		result[frame] = sampleUnitFlagsAtTime(spans, timeMS)
	}
	// ユニット境界の急峻な段差を抑えるため、3フレーム窓（20ms）で軽く平滑化する。
	if frameCount >= 3 {
		smoothed := make([]worldrender.FrameFlags, frameCount)
		smoothed[0] = result[0]
		smoothed[frameCount-1] = result[frameCount-1]
		for frame := 1; frame < frameCount-1; frame++ {
			smoothed[frame] = worldrender.BlendFrameFlags(result[frame-1], result[frame], result[frame+1])
		}
		return smoothed
	}
	return result
}

// sampleUnitFlagsAtTimeは先行発声を含む音響区間（NoteStartMS - EffectivePreutteranceMS）を基準に
// フレームのフラグを決め、隣接ユニットのオーバーラップ区間では線形補間する。
func sampleUnitFlagsAtTime(spans []unitFlagSpan, timeMS float64) worldrender.FrameFlags {
	if len(spans) == 0 {
		return worldrender.FrameFlags{}
	}
	if timeMS <= spans[0].startMS {
		return spans[0].flags
	}
	for k := 0; k < len(spans)-1; k++ {
		curr := spans[k]
		next := spans[k+1]
		fadeStart := next.startMS
		fadeEnd := fadeStart
		if next.startMS < curr.endMS && next.overlapMS > 0 {
			fadeEnd = math.Min(next.endMS, fadeStart+next.overlapMS)
		}
		if timeMS < fadeStart {
			return curr.flags
		}
		if fadeEnd > fadeStart && timeMS < fadeEnd {
			t := (timeMS - fadeStart) / (fadeEnd - fadeStart)
			return worldrender.LerpFrameFlags(curr.flags, next.flags, t)
		}
	}
	return spans[len(spans)-1].flags
}
