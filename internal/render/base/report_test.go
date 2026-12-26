package base

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
)

func TestRenderedPlanJoinsReportWithoutChangingPlan(t *testing.T) {
	build := func() *plan.Plan {
		return &plan.Plan{Morae: []linguistics.Mora{{Consonant: "k", Vowel: "a"}}, Tone: "A4", DurationMS: 100, Units: []plan.Unit{
			{Role: "mora", AliasKind: "CV", DurationMS: 100, PreutteranceMS: 80, OverlapMS: 20, ConsonantMS: 90, EnergyFactor: .5},
		}}
	}
	p := build()
	phrase := prepareClassic(p, Config{})
	phrase.applyFlags(p, "g-5", nil)
	if !reflect.DeepEqual(p, build()) {
		t.Fatalf("rendering changed the plan: %+v", p)
	}
	data, err := json.Marshal(phrase.report.Rendered(p))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		LeadingMarginMS float64 `json:"leading_margin_ms"`
		Units           []struct {
			PreutteranceMS          float64 `json:"preutterance_ms"`
			EffectivePreutteranceMS float64 `json:"effective_preutterance_ms"`
			EffectiveFlags          string  `json:"effective_flags"`
			ResamplerVolume         int     `json:"resampler_volume"`
			TargetF0Hz              float64 `json:"target_f0_hz"`
		} `json:"units"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	unit := got.Units[0]
	if got.LeadingMarginMS != 80 || unit.PreutteranceMS != 80 || unit.EffectivePreutteranceMS != 80 || unit.EffectiveFlags == "" || unit.ResamplerVolume != 50 || unit.TargetF0Hz != 440 {
		t.Fatalf("rendered plan = %s", data)
	}
}
