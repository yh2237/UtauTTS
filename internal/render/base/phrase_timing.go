package base

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
	"github.com/yh2237/UtauTTS/internal/plan"
)

type classicTiming struct{}

func (classicTiming) adjustCV(p *plan.Plan, i int, adjusted *plan.Unit) {
	u := p.Units[i]
	if !HasCVOnset(p, i) {
		return
	}
	if p.SingleCV {
		if u.PreutteranceMS <= adjusted.PreutteranceMS {
			return
		}
		ratio := adjusted.PreutteranceMS / u.PreutteranceMS
		adjusted.OverlapMS = math.Min(adjusted.OverlapMS, SingleCVOverlapMS(p, u, u.PreutteranceMS)*ratio)
	} else if !protectPreviousVowel(p, i, adjusted) {
		return
	}

	minimum := math.Min(u.PreutteranceMS/2, SingleCVMaximumPreutteranceMS)
	if minimum <= adjusted.PreutteranceMS {
		return
	}
	if i > 0 {
		prev := p.Units[i-1]
		if !prev.Silent && prev.NoteStartMS+prev.DurationMS >= u.NoteStartMS {
			minimum = math.Min(minimum, prev.DurationMS)
			if minimum <= adjusted.PreutteranceMS {
				return
			}
			intrusion := math.Min(adjusted.PreutteranceMS-adjusted.OverlapMS, prev.DurationMS/2)
			adjusted.OverlapMS = minimum - intrusion
		}
	}
	adjusted.PreutteranceMS = minimum
}

func protectPreviousVowel(p *plan.Plan, i int, adjusted *plan.Unit) bool {
	if i == 0 || adjusted.OverlapMS <= 0 || adjusted.PlacementOverride {
		return false
	}
	prev := &p.Units[i-1]
	if prev.Silent || prev.Role != "mora" || prev.DurationMS <= 0 || prev.NoteStartMS+prev.DurationMS < adjusted.NoteStartMS {
		return false
	}
	reserve := math.Max(SingleCVMinimumVowelTailMS, prev.DurationMS*SingleCVVowelTailRatio)
	limit := math.Max(prev.DurationMS*SingleCVPreutteranceRatio, prev.DurationMS-reserve)
	if limit >= adjusted.PreutteranceMS {
		return false
	}
	adjusted.OverlapMS *= limit / adjusted.PreutteranceMS
	adjusted.PreutteranceMS = limit
	return true
}

func (classicTiming) resolveTiming(p *plan.Plan, i int, phone *RenderPhone, _ Config) EffectiveTiming {
	u := &p.Units[i]
	return resolveFixedRange(u, phone.Timing, IsVCVUnit(*u))
}

type worldTiming []WorldPhone

func (phones worldTiming) adjustCV(p *plan.Plan, i int, adjusted *plan.Unit) {
	format := FormatProfileFor(p)
	if format.SkipLeadingSilence && !SpeechStop(p, *adjusted) {
		profile := adjusted.SpeechProfile
		if profile != nil && profile.ActivityConfidence >= 0.6 && profile.ActivityStartMS > 6 && adjusted.PreutteranceMS > 8 {
			pre := math.Max(8, adjusted.PreutteranceMS-profile.ActivityStartMS+6)
			adjusted.OverlapMS *= pre / adjusted.PreutteranceMS
			adjusted.PreutteranceMS = pre
		}
	}
	if format.HalveAfterObstruent && followsObstruent(p, i) {
		adjusted.PreutteranceMS *= .5
		adjusted.OverlapMS *= .5
	}
	if !p.SingleCV {
		return
	}
	u := p.Units[i]
	adjusted.OverlapMS = SingleCVOverlapMS(p, *adjusted, adjusted.PreutteranceMS)
	if !IsVCVUnit(u) && SingleCVOnset(p, u) == "" && SingleCVMoraBoundaryEligible(p, u.Position) {
		phones[i].Legato = true
		adjusted.PreutteranceMS = math.Min(60, adjusted.PreutteranceMS)
		adjusted.OverlapMS = adjusted.PreutteranceMS
	}
}

func followsObstruent(p *plan.Plan, i int) bool {
	if i == 0 || p.Units[i-1].Silent || p.Units[i-1].Position+1 != p.Units[i].Position || p.Units[i].Position >= len(p.Morae) || p.Morae[p.Units[i].Position].Vowel == "" {
		return false
	}
	sound := linguistics.ConsonantSound(p.Language, p.Morae[p.Units[i-1].Position].Text)
	return phonetics.HasBurst(sound) || phonetics.IsObstruent(sound) && !phonetics.IsVoiced(sound)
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
