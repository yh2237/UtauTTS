package plan

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type SourceTiming struct {
	OffsetMS, FixedMS, CutoffMS, PreutteranceMS, OverlapMS float64
}

func (u *Unit) InputTiming() SourceTiming {
	return SourceTiming{OffsetMS: u.OffsetMS, FixedMS: u.ConsonantMS, CutoffMS: u.CutoffMS, PreutteranceMS: u.PreutteranceMS, OverlapMS: u.OverlapMS}
}

func (u *Unit) OriginalTiming() SourceTiming {
	if u.originalTiming != nil {
		return *u.originalTiming
	}
	return u.InputTiming()
}

func (u *Unit) preserveTiming() {
	if u.originalTiming == nil {
		original := u.InputTiming()
		u.originalTiming = &original
	}
}

func (cfg Config) attachProfile(bank *voicebank.Bank, selection *voicebank.Selection, unit *Unit, mora linguistics.Mora, singleCV bool) {
	if cfg.MetadataOnly || unit.Silent {
		return
	}
	if unit.Role == "ending" {
		if !containsStopPhone(unit.CodaPhones) {
			return
		}
	} else {
		if mora.Vowel == "" || mora.Vowel == "cl" {
			return
		}
		vcv := unit.AliasKind == string(voicebank.AliasVCV) || voicebank.IsContextVCVAlias(unit.Alias)
		if !singleCV && !vcv && !stopPhone(mora.Consonant) && !(cfg.StretchAdapt && japaneseSpeechMora(mora)) {
			return
		}
	}
	profile := bank.CalibrateSpeech(selection.Entry)
	unit.SpeechProfile = &profile
}

func containsStopPhone(phones []string) bool {
	for _, phone := range phones {
		if stopPhone(phone) {
			return true
		}
	}
	return false
}

func stopPhone(phone string) bool {
	switch strings.ToLower(strings.TrimSpace(phone)) {
	case "p", "b", "t", "d", "k", "g", "q", "cl", "py", "by", "ty", "dy", "ky", "gy":
		return true
	default:
		return false
	}
}

func japaneseSpeechMora(mora linguistics.Mora) bool {
	return mora.Language == "" || mora.Language == linguistics.LanguageJapanese
}
