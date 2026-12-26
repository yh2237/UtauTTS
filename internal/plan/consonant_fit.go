package plan

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

const (
	consonantLeadMS     = phoneJoinWidthMS / 2
	consonantFadeMS     = 20.0
	vowelEntryMS        = 20.0
	vowelEntryShare     = 0.4
	vowelGuardMS        = 12.0
	vowelGuardShare     = 0.3
	burstLeadMS         = 4.0
	shortestBurstMS     = 8.0
	longestReleaseShare = 0.75
	fittedTailMS        = 45.0
)

type consonantFit struct {
	span                 voicebank.ConsonantSpan
	closed, gap, vowel   bool
	sourceMS, timelineMS []float64
}

func (cfg Config) fitConsonant(bank *voicebank.Bank, item *phoneUnit, language string, phones []PhoneTiming) *consonantFit {
	if !cfg.FitConsonants || item.unit.Silent || item.first >= item.boundary || item.release {
		return nil
	}
	if role := phones[item.first].Role; role != "onset" && role != "coda" {
		return nil
	}
	symbol := phones[item.first].Symbol
	closed := ClosedPhone(language, symbol) || language == linguistics.LanguageEnglish && (symbol == "ch" || symbol == "jh")
	span, ok := bank.ConsonantSpan(item.entry, closed)
	if !ok {
		return nil
	}
	return &consonantFit{span: span, closed: closed, gap: closed && !span.HasClosure(), vowel: item.boundary <= item.last}
}

func (fit *consonantFit) anchor(sourceMS, timelineMS float64) {
	fit.sourceMS, fit.timelineMS = append(fit.sourceMS, sourceMS), append(fit.timelineMS, timelineMS)
}

func (fit *consonantFit) place(unit *Unit, startMS float64, beforeSilence bool) {
	span, end, endMS := fit.span, unit.PreutteranceMS, unit.NoteStartMS
	length := endMS - startMS
	if !fit.vowel {
		end -= min(vowelGuardMS, vowelGuardShare*(end-max(span.StartMS, span.ReleaseMS)))
	}
	lead := min(consonantLeadMS, span.StartMS)
	switch {
	case fit.closed:
		release := min(end-span.ReleaseMS, longestReleaseShare*length)
		if !fit.vowel && beforeSilence {
			endMS = min(endMS, startMS+stopClosureRatio*length+release)
		}
		switch {
		case fit.gap && release < 1:
			fit.anchor(max(0, end-shortestBurstMS), endMS-min(shortestBurstMS, end))
		case fit.gap:
			lead = min(burstLeadMS, span.ReleaseMS)
			fit.anchor(span.ReleaseMS-lead, endMS-release-lead)
		default:
			if lead >= 1 {
				fit.anchor(span.StartMS-lead, startMS-lead)
			}
			fit.anchor(span.StartMS, startMS)
			if release >= 1 {
				fit.anchor(span.ReleaseMS, endMS-release)
			}
		}
	case length > end-span.StartMS || span.AfterClosure:
		if span.AfterClosure {
			fit.anchor(span.StartMS, startMS-consonantLeadMS)
		} else if fit.anchor(span.StartMS-lead, startMS-consonantLeadMS); lead == consonantLeadMS {
			fit.anchor(span.StartMS, startMS)
		}
		entry := min(vowelEntryMS, vowelEntryShare*(end-span.StartMS))
		fit.anchor(end-entry, endMS-entry)
	case !fit.vowel:
		lead = min(consonantLeadMS, end-length)
		fit.anchor(end-length-lead, startMS-lead)
	default:
		return
	}
	fit.anchor(end, endMS)
	unit.preserveTiming()
	if !fit.vowel {
		unit.NoteStartMS -= min(consonantFadeMS, length/2)
	}
	unit.PreutteranceMS = unit.NoteStartMS - fit.timelineMS[0]
}

func (fit *consonantFit) apply(unit *Unit) {
	if len(fit.sourceMS) == 0 {
		return
	}
	last := len(fit.sourceMS) - 1
	end, endMS := fit.sourceMS[last], fit.timelineMS[last]
	rest, needed := fit.span.LengthMS-end, unit.NoteStartMS+unit.DurationMS+fittedTailMS-endMS
	if !fit.vowel {
		rest = 1
	}
	if fixed := unit.ConsonantMS - end; needed > rest && fixed > 1 && rest > fixed+1 {
		fit.anchor(end+fixed, endMS+fixed)
	}
	fit.anchor(end+rest, endMS+max(rest, needed))
	unit.SpeechSourceAnchorsMS = fit.sourceMS
	unit.SpeechTargetAnchorsMS = make([]float64, len(fit.timelineMS))
	for i, ms := range fit.timelineMS {
		unit.SpeechTargetAnchorsMS[i] = ms - unit.NoteStartMS
	}
}
