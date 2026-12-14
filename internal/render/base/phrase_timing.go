package base

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
)

type classicTiming struct{}

func (classicTiming) adjustCV(p *plan.Plan, i int, adjusted *plan.Unit) {
	u := p.Units[i]
	if HasCVOnset(p, u) && u.PreutteranceMS > adjusted.PreutteranceMS {
		ratio := adjusted.PreutteranceMS / u.PreutteranceMS
		adjusted.OverlapMS = math.Min(adjusted.OverlapMS, SingleCVOverlapMS(p, u, u.PreutteranceMS)*ratio)
	}
}

func (classicTiming) resolveTiming(p *plan.Plan, i int, phone *RenderPhone, _ Config) EffectiveTiming {
	u := &p.Units[i]
	return resolveFixedRange(u, phone.Timing, IsVCVUnit(*u))
}

type worldTiming []WorldPhone

func (phones worldTiming) adjustCV(p *plan.Plan, i int, adjusted *plan.Unit) {
	u := p.Units[i]
	adjusted.OverlapMS = SingleCVOverlapMS(p, *adjusted, adjusted.PreutteranceMS)
	if !IsVCVUnit(u) && SingleCVOnset(p, u) == "" && SingleCVMoraBoundaryEligible(p, u.Position) {
		phones[i].Legato = true
		adjusted.PreutteranceMS = math.Min(60, adjusted.PreutteranceMS)
		adjusted.OverlapMS = adjusted.PreutteranceMS
	}
}

func (worldTiming) resolveTiming(p *plan.Plan, i int, phone *RenderPhone, cfg Config) EffectiveTiming {
	u := &p.Units[i]
	t := AdaptStretchTiming(*u, phone.Timing, cfg.ReleaseMS, cfg.StretchAdapt, cfg.StretchAdaptStrength)
	if !u.Silent {
		u.CodaBoundaryLimited = phone.Placement.CodaLimited
	}
	u.CVTimingApplied = t.CVApplied
	u.CVTimingWarnings = append([]string(nil), t.CVWarnings...)
	u.StretchAdapted = t.StretchAdapted
	u.StretchLimitReason = t.StretchLimitReason
	return resolveFixedRange(u, t, p.SingleCV)
}

func resolveFixedRange(u *plan.Unit, t EffectiveTiming, keepAdjusted bool) EffectiveTiming {
	if !u.Silent && !t.StretchAdapted && (u.Role != "mora" || !keepAdjusted) {
		t.ConsonantMS, t.Scale = u.ConsonantMS, 1
	}
	return t
}
