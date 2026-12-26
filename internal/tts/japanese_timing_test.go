package tts

import (
	"math"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/speechtimeline"
)

func TestJapaneseTimelineBuildsPhraseTimeline(t *testing.T) {
	p := &plan.Plan{LeadingMarginMS: 20, Units: []plan.Unit{
		{Position: 0, Role: "mora", Mora: "あ", NoteStartMS: 0, DurationMS: 120},
		{Position: 1, Role: "transition", Mora: "す", NoteStartMS: 120, DurationMS: 90, EffectivePreutteranceMS: 90},
		{Position: 1, Role: "mora", Mora: "す", NoteStartMS: 120, DurationMS: 120, EffectivePreutteranceMS: 72},
		{Position: 2, Role: "mora", Mora: "か", NoteStartMS: 240, DurationMS: 120, EffectivePreutteranceMS: 60},
	}}
	timeline := speechtimeline.PhoneTimelineWithSilentGaps(japaneseMorae(p), p.LeadingMarginMS, 40)
	if len(timeline.Spans) != 7 || timeline.Spans[0].Label != "sil" || timeline.Spans[1].Label != "a" || timeline.Spans[6].Label != "sil" {
		t.Fatalf("spans = %+v", timeline.Spans)
	}
	// 遷移ユニットのVC長90msを子音長に使い、sは先行発声から始まる。
	if s := timeline.Spans[2]; s.Label != "s" || math.Abs(s.Start-0.05) > 1e-9 || math.Abs(s.End-0.14) > 1e-9 {
		t.Fatalf("CVVC transition span = %+v, want 0.05..0.14", s)
	}
	if a := timeline.Spans[1]; math.Abs(a.End-0.05) > 1e-9 {
		t.Fatalf("previous vowel was not cut at the consonant onset: %+v", a)
	}
	if k := timeline.Spans[4]; k.Label != "k" || math.Abs(k.Start-0.20) > 1e-9 || math.Abs(k.End-0.26) > 1e-9 {
		t.Fatalf("CV consonant span = %+v, want 0.20..0.26", k)
	}
	if len(timeline.Starts) != 3 || math.Abs(timeline.Starts[0]-0.02) > 1e-9 || math.Abs(timeline.Starts[2]-0.26) > 1e-9 {
		t.Fatalf("starts = %v", timeline.Starts)
	}
	if len(timeline.Ends) != 1 || math.Abs(timeline.Ends[0]-0.38) > 1e-9 {
		t.Fatalf("ends = %v", timeline.Ends)
	}
}

func TestJapaneseTimelineLabelsPauseAndSilentSokuon(t *testing.T) {
	morae, err := linguistics.ParseKana("きって、あ")
	if err != nil {
		t.Fatal(err)
	}
	p := &plan.Plan{LeadingMarginMS: 20, Morae: morae, Units: []plan.Unit{
		{Position: 0, Role: "mora", Mora: "き", NoteStartMS: 0, DurationMS: 120, EffectivePreutteranceMS: 40},
		{Position: 1, Role: "mora", Mora: "っ", Silent: true, NoteStartMS: 120, DurationMS: 120},
		{Position: 2, Role: "mora", Mora: "て", NoteStartMS: 240, DurationMS: 120, EffectivePreutteranceMS: 40},
		{Position: 4, Role: "mora", Mora: "あ", NoteStartMS: 480, DurationMS: 120},
	}}
	timeline := speechtimeline.PhoneTimelineWithSilentGaps(japaneseMorae(p), p.LeadingMarginMS, 65)
	var labels []string
	for _, span := range timeline.Spans {
		labels = append(labels, span.Label)
	}
	want := []string{"k", "i", "cl", "t", "e", "sil", "a", "sil"}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("labels = %v, want %v (spans %+v)", labels, want, timeline.Spans)
	}
	if cl := timeline.Spans[2]; math.Abs(cl.Start-0.14) > 1e-9 || math.Abs(cl.End-0.22) > 1e-9 {
		t.Fatalf("silent sokuon closure = %+v, want 0.14..0.22", cl)
	}
	if pause := timeline.Spans[5]; math.Abs(pause.Start-0.38) > 1e-9 || math.Abs(pause.End-0.50) > 1e-9 {
		t.Fatalf("short pause = %+v, want 0.38..0.50", pause)
	}
	if !reflect.DeepEqual(timeline.Starts, []float64{0.02, 0.14, 0.26, 0.50}) {
		t.Fatalf("starts = %v", timeline.Starts)
	}
}
