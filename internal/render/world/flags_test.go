package world

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

func TestBuildWorldFrameFlagsCoversPreutteranceAndOverlap(t *testing.T) {
	p := &base.WorldPhrase{F0: base.F0Track{Hz: make([]float64, 50)}, RenderPhrase: &base.RenderPhrase{Flags: "g0",
		Phones: []base.RenderPhone{
			{
				Alias:          "あ",
				NoteStartMS:    0,
				DurationMS:     120,
				Timing:         base.EffectiveTiming{PreutteranceMS: 0, OverlapMS: 0},
				Flags:          "",
				EffectiveFlags: "g0",
			},
			{
				Alias:          "か",
				NoteStartMS:    120,
				DurationMS:     120,
				Timing:         base.EffectiveTiming{PreutteranceMS: 60, OverlapMS: 20},
				Flags:          "b+40VO0",
				EffectiveFlags: "g0b+40VO0",
			},
		},
	}}

	frames := buildWorldFrameFlags(p)
	if len(frames) != 50 {
		t.Fatalf("got %d frames, want 50", len(frames))
	}
	if p.Phones[0].Flags != "" || p.Phones[1].Flags != "b+40VO0" {
		t.Fatalf("unit.Flags mutated: %q, %q", p.Phones[0].Flags, p.Phones[1].Flags)
	}

	// 40ms（frame 4, worldFrameMS=10ms）は「あ」の中なので中立。
	if got := frames[4][worldrender.FlagConsonantGain]; math.Abs(got) > 1e-6 {
		t.Fatalf("frame@40ms ConsonantGain = %v, want 0", got)
	}
	// 70ms（frame 7）はオーバーラップ区間 [60ms, 80ms] の中央なので約半分（20）に線形補間される。
	if got := frames[7][worldrender.FlagConsonantGain]; math.Abs(got-20) > 2 {
		t.Fatalf("frame@70ms (overlap midpoint) ConsonantGain = %v, want ~20", got)
	}
	// 100ms（frame 10）は「か」の子音区間 [80ms, 120ms] なので、ノート開始前でも「か」のフラグが100%適用される。
	if got := frames[10][worldrender.FlagConsonantGain]; math.Abs(got-40) > 1e-6 {
		t.Fatalf("frame@100ms (consonant preutterance) ConsonantGain = %v, want 40", got)
	}
	if got := frames[10][worldrender.FlagVoicingReduction]; math.Abs(got-100) > 1e-6 {
		t.Fatalf("frame@100ms (consonant preutterance) VoicingReduction = %v, want 100", got)
	}
}
