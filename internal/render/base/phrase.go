package base

import (
	"errors"
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/audiodsp/wav"
)

type RenderPhrase struct {
	Flags                       string
	OutputDurationMS, LeadingMS float64
	Phones                      []RenderPhone
}

type RenderPhone struct {
	Alias, Path                         string
	Silent                              bool
	Flags, EffectiveFlags               string
	Pan                                 int
	Volume                              float64
	Source, Input                       plan.SourceTiming
	NoteStartMS, DurationMS, PositionMS float64
	Timing                              EffectiveTiming
	Placement                           OpenUtauPhoneTiming
	Envelope                            []EnvelopePoint
}

func RenderPlan(renderer Renderer, p *plan.Plan, cfg Config) (*wav.PCM, error) {
	if err := ContextError(cfg.Context); err != nil {
		return nil, err
	}
	if p == nil || len(p.Units) == 0 {
		return nil, errors.New("empty synthesis plan")
	}
	if err := plan.ValidateCVVC(p.CVVCTiming, p.CVVCTransitionGain); err != nil {
		return nil, err
	}
	switch engine := renderer.(type) {
	case ClassicRenderer:
		phrase := prepareClassic(p, cfg)
		return engine.Render(phrase, cfg.classicConfig())
	case WorldRenderer:
		phrase, err := prepareWorld(p, cfg)
		if err != nil {
			return nil, err
		}
		out, err := engine.Render(phrase, WorldConfig{Context: cfg.Context, WorldEnginePath: cfg.WorldEnginePath})
		if err != nil {
			return nil, err
		}
		if err := applySpeechResults(p, out.Speech); err != nil {
			return nil, err
		}
		return out.Audio, nil
	default:
		return nil, errors.New("unsupported renderer input")
	}
}

type timingRules interface {
	adjustCV(*plan.Plan, int, *plan.Unit)
	resolveTiming(*plan.Plan, int, *RenderPhone, Config) EffectiveTiming
}

func preparePhrase(p *plan.Plan, cfg Config, rules timingRules) *RenderPhrase {
	phones := make([]RenderPhone, len(p.Units))
	units := append([]plan.Unit(nil), p.Units...)
	for i, u := range p.Units {
		t := NormalizePlanTiming(p, u, cfg.ReleaseMS)
		phones[i] = RenderPhone{
			Alias: u.Alias, Path: u.Source, Silent: u.Silent,
			Flags: u.Flags, EffectiveFlags: u.EffectiveFlags, Pan: u.Pan,
			Source: u.OriginalTiming(), Input: u.InputTiming(),
			NoteStartMS: u.NoteStartMS, DurationMS: u.DurationMS, Timing: t,
		}
		if u.Silent || u.Role != "mora" || (!p.SingleCV && !IsVCVUnit(u)) {
			continue
		}
		adjusted := &units[i]
		adjusted.PreutteranceMS = t.PreutteranceMS
		adjusted.OverlapMS = t.OverlapMS
		if p.SingleCV {
			rules.adjustCV(p, i, adjusted)
		}
	}
	placements, start := OpenUtauPhoneTimingsWithCoda(units, p.CVVCTiming, true)
	leading := LimitLeadingPreutterance(math.Max(0, -start), cfg.LeadingPreutteranceMS)
	p.LeadingMarginMS = leading
	for i := range phones {
		u, phone := &p.Units[i], &phones[i]
		placement := placements[i]
		phone.Placement = placement
		phone.PositionMS = phone.NoteStartMS - placement.Preutter + leading
		t := rules.resolveTiming(p, i, phone, cfg)
		if !u.Silent {
			t.PreutteranceMS, t.OverlapMS = placement.Preutter, placement.Overlap
			phone.Envelope = OpenUtauEnvelopeFromTiming(*u, placement)
			if p.CVVCPreBoundaryFade && u.Role == "transition" {
				phone.Envelope = CVVCPreBoundaryEnvelope(phone.Envelope, placement)
			}
		}
		phone.Timing = t
		u.TimingScale = t.Scale
		u.EffectivePreutteranceMS = t.PreutteranceMS
		u.EffectiveConsonantMS = t.ConsonantMS
		u.EffectiveOverlapMS = t.OverlapMS
		u.IntonationFactor = 1
	}
	return &RenderPhrase{
		Flags: cfg.Flags, Phones: phones, LeadingMS: leading,
		OutputDurationMS: p.DurationMS + cfg.ReleaseMS + leading,
	}
}

func HasCVOnset(p *plan.Plan, u plan.Unit) bool {
	return p.SingleCV && !u.Silent && u.Role == "mora" && !IsVCVUnit(u) && SingleCVOnset(p, u) != ""
}
