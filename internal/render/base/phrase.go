package base

import (
	"errors"
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/audiodsp/wav"
)

type RenderPhrase struct {
	OutputDurationMS, LeadingMS float64
	Phones                      []RenderPhone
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

func ApplyEffectiveUnitFlags(synthesisPlan *plan.Plan, utteranceFlags string, descriptors []flags.Descriptor) {
	if synthesisPlan == nil {
		return
	}
	for i := range synthesisPlan.Units {
		unit := &synthesisPlan.Units[i]
		if unit.Silent {
			unit.EffectiveFlags = ""
			continue
		}
		unit.EffectiveFlags = flags.MergeUnit(descriptors, utteranceFlags, unit.Flags)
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

func RenderPlan(renderer Renderer, p *plan.Plan, cfg Config) (*wav.PCM, error) {
	if err := checkPlan(p, cfg); err != nil {
		return nil, err
	}
	switch engine := renderer.(type) {
	case ClassicRenderer:
		ApplyEffectiveUnitFlags(p, cfg.Flags, engine.FlagDescriptors(cfg.classicConfig()))
		phrase := prepareClassic(p, cfg)
		return engine.Render(phrase, cfg.classicConfig())
	case WorldRenderer:
		ApplyEffectiveUnitFlags(p, cfg.Flags, engine.FlagDescriptors())
		phrase, err := prepareWorld(p, cfg)
		if err != nil {
			return nil, err
		}
		out, err := engine.Render(phrase, cfg.worldConfig())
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
	formatProfile := FormatProfileFor(p)
	for i := range units {
		units[i].NoteStartMS += units[i].ClosureMS
		units[i].DurationMS -= units[i].ClosureMS
		u := units[i]
		t := NormalizePlanTiming(p, u, cfg.ReleaseMS)
		phones[i] = RenderPhone{
			Alias: u.Alias, Path: u.Source, Silent: u.Silent,
			EffectiveFlags: u.EffectiveFlags, Pan: u.Pan,
			Input:       u.InputTiming(),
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
	p.LeadingMarginMS = leading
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
		u.TimingScale = t.Scale
		u.EffectivePreutteranceMS = t.PreutteranceMS
		u.EffectiveConsonantMS = t.ConsonantMS
		u.EffectiveOverlapMS = t.OverlapMS
		u.IntonationFactor = 1
	}
	return &RenderPhrase{
		Phones: phones, LeadingMS: leading,
		OutputDurationMS: p.DurationMS + cfg.ReleaseMS + leading,
	}
}
