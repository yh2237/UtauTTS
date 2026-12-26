package base

import (
	"github.com/yh2237/audiodsp/wav"

	"github.com/yh2237/UtauTTS/internal/plan"
)

type Result struct {
	Audio  *wav.PCM
	Report Report
}

type Report struct {
	TargetF0        *F0Track
	PitchBase       *F0Track
	LeadingMarginMS float64
	Units           []UnitReport
}

type WorldRenderMode string

const (
	WorldRenderModeAdaptive      WorldRenderMode = "adaptive"
	WorldRenderModeV13Compatible WorldRenderMode = "v1.3-compatible"
)

type UnitReport struct {
	CodaBoundaryLimited     bool            `json:"coda_boundary_limited,omitempty"`
	WorldRenderMode         WorldRenderMode `json:"world_render_mode,omitempty"`
	WorldRenderReason       string          `json:"world_render_reason,omitempty"`
	WorldGapRepairEligible  bool            `json:"world_gap_repair_eligible,omitempty"`
	WorldGapRepairReason    string          `json:"world_gap_repair_reason,omitempty"`
	SpeechRetimeApplied     bool            `json:"speech_retime_applied,omitempty"`
	SpeechJoinApplied       bool            `json:"speech_join_applied,omitempty"`
	StopBurstApplied        bool            `json:"stop_burst_applied,omitempty"`
	StopBurstGain           float64         `json:"stop_burst_gain,omitempty"`
	StopBurstReason         string          `json:"stop_burst_reason,omitempty"`
	CVTimingApplied         bool            `json:"cv_timing_applied,omitempty"`
	CVTimingWarnings        []string        `json:"cv_timing_warnings,omitempty"`
	StretchAdapted          bool            `json:"stretch_adapted,omitempty"`
	StretchLimitReason      string          `json:"stretch_limit_reason,omitempty"`
	EffectiveVolume         int             `json:"-"`
	EffectiveFlags          string          `json:"effective_flags,omitempty"`
	TimingScale             float64         `json:"timing_scale"`
	EffectivePreutteranceMS float64         `json:"effective_preutterance_ms"`
	EffectiveConsonantMS    float64         `json:"effective_consonant_ms"`
	EffectiveOverlapMS      float64         `json:"effective_overlap_ms"`
	SourceF0Hz              float64         `json:"source_f0_hz,omitempty"`
	TargetF0Hz              float64         `json:"target_f0_hz,omitempty"`
	IntonationFactor        float64         `json:"intonation_factor"`
}

type RenderedPlan struct {
	*plan.Plan
	LeadingMarginMS float64        `json:"leading_margin_ms,omitempty"`
	Units           []RenderedUnit `json:"units"`
}

type RenderedUnit struct {
	plan.Unit
	UnitReport
}

func (report Report) Rendered(p *plan.Plan) *RenderedPlan {
	rendered := &RenderedPlan{Plan: p, LeadingMarginMS: report.LeadingMarginMS, Units: make([]RenderedUnit, len(p.Units))}
	for i, unit := range p.Units {
		if i < len(report.Units) {
			rendered.Units[i].UnitReport = report.Units[i]
			unit.ResamplerVolume = report.Units[i].EffectiveVolume
		}
		rendered.Units[i].Unit = unit
	}
	return rendered
}
