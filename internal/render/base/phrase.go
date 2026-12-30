package base

import (
	"errors"
	"math"

	"github.com/yh2237/UtauTTS/internal/flags"
	"github.com/yh2237/UtauTTS/internal/plan"
)

type RenderPhrase struct {
	OutputDurationMS, LeadingMS float64
	Phones                      []RenderPhone

	report Report
}

type RenderPhone struct {
	Alias, Path                         string
	Silent                              bool
	EffectiveFlags                      string
	Pan                                 int
	Volume                              float64
	Input                               plan.SourceTiming
	NoteStartMS, DurationMS, PositionMS float64
	Timing                              EffectiveTiming
	Placement                           OpenUtauPhoneTiming
	Envelope                            []EnvelopePoint
}

func (r *RenderPhrase) applyFlags(p *plan.Plan, utteranceFlags string, descriptors []flags.Descriptor) {
	for i, unit := range p.Units {
		if !unit.Silent {
			merged := flags.MergeUnit(descriptors, utteranceFlags, unit.Flags)
			r.Phones[i].EffectiveFlags, r.report.Units[i].EffectiveFlags = merged, merged
		}
	}
}

func checkPlan(p *plan.Plan, cfg Config) error {
	if err := ContextError(cfg.Context); err != nil {
		return err
	}
	if p == nil || len(p.Units) == 0 {
		return errors.New("empty synthesis plan")
	}
	return plan.ValidateCVVC(p.CVVCTiming, p.CVVCTransitionGain)
}

func RenderPlan(renderer Renderer, p *plan.Plan, cfg Config) (*Result, error) {
	if err := checkPlan(p, cfg); err != nil {
		return nil, err
	}
	switch engine := renderer.(type) {
	case ClassicRenderer:
		phrase := prepareClassic(p, cfg)
		phrase.applyFlags(p, cfg.Flags, engine.FlagDescriptors(cfg.classicConfig()))
		audio, err := engine.Render(phrase, cfg.classicConfig())
		if err != nil {
			return nil, err
		}
		return &Result{Audio: audio, Report: phrase.report}, nil
	case WorldRenderer:
		phrase, err := prepareWorld(p, cfg, MeasureWorldPitches)
		if err != nil {
			return nil, err
		}
		phrase.applyFlags(p, cfg.Flags, engine.FlagDescriptors())
		out, err := engine.Render(phrase, cfg.worldConfig())
		if err != nil {
			return nil, err
		}
		if err := phrase.applySpeechResults(out.Speech); err != nil {
			return nil, err
		}
		return &Result{Audio: out.Audio, Report: phrase.report}, nil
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
	formatProfile := FormatProfileFor(p)
	for i := range units {
		units[i].NoteStartMS += units[i].ClosureMS
		units[i].DurationMS -= units[i].ClosureMS
		u := units[i]
		t := NormalizePlanTiming(p, u, cfg.ReleaseMS)
		phones[i] = RenderPhone{
			Alias: u.Alias, Path: u.Source, Silent: u.Silent,
			Pan: u.Pan, Input: u.InputTiming(),
			NoteStartMS: u.NoteStartMS, DurationMS: u.DurationMS, Timing: t,
		}
		if u.Silent {
			continue
		}
		adjusted := &units[i]
		if u.Role == "mora" && (p.SingleCV || IsVCVUnit(u)) {
			adjusted.PreutteranceMS = t.PreutteranceMS
			adjusted.OverlapMS = t.OverlapMS
		}
		formatProfile.ApplyUnitOverlap(p, adjusted)
		if u.Role == "mora" {
			rules.adjustCV(p, i, adjusted)
		}
	}
	placements, start := OpenUtauPhoneTimingsWithCoda(units, p.CVVCTiming, true)
	leading := LimitLeadingPreutterance(math.Max(0, -start), cfg.LeadingPreutteranceMS)
	report := Report{LeadingMarginMS: leading, Units: make([]UnitReport, len(phones))}
	for i := range phones {
		u, phone := &p.Units[i], &phones[i]
		placement := placements[i]
		phone.Placement = placement
		phone.PositionMS = phone.NoteStartMS - placement.Preutter + leading
		t := rules.resolveTiming(p, i, phone, cfg)
		if !u.Silent {
			t.PreutteranceMS, t.OverlapMS = placement.Preutter, placement.Overlap
			phone.Envelope = OpenUtauEnvelopeFromTiming(units[i], placement)
			if p.CVVCPreBoundaryFade && u.Role == "transition" {
				phone.Envelope = CVVCPreBoundaryEnvelope(phone.Envelope, placement)
			}
		}
		phone.Timing = t
		report.Units[i] = UnitReport{
			TimingScale: t.Scale, EffectivePreutteranceMS: t.PreutteranceMS, EffectiveConsonantMS: t.ConsonantMS,
			EffectiveOverlapMS: t.OverlapMS, EffectiveVolume: u.ResamplerVolume, IntonationFactor: 1,
		}
	}
	return &RenderPhrase{
		Phones: phones, LeadingMS: leading,
		OutputDurationMS: p.DurationMS + cfg.ReleaseMS + leading,
		report:           report,
	}
}
