package plan

import (
	"slices"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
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
	if needsSpeechProfile(cfg, unit, mora, singleCV) {
		profile := bank.CalibrateSpeech(selection.Entry)
		unit.SpeechProfile = &profile
	}
}

func needsSpeechProfile(cfg Config, unit *Unit, mora linguistics.Mora, singleCV bool) bool {
	if mora.SingleConsonant() {
		return true
	}
	if unit.Role == "ending" {
		return slices.ContainsFunc(unit.CodaPhones, func(phone string) bool { return IsStop(mora.Language, phone) })
	}
	if mora.Vowel == "" || mora.Vowel == "cl" {
		return false
	}
	vcv := unit.AliasKind == string(voicebank.AliasVCV) || voicebank.IsContextVCVAlias(unit.Alias)
	return singleCV || vcv || IsStop(mora.Language, mora.Consonant) || cfg.StretchAdapt
}

func HasBurst(language, consonant string) bool {
	return phonetics.HasBurst(linguistics.ConsonantSound(language, consonant))
}

func IsStop(language, consonant string) bool {
	return phonetics.MannerOf(linguistics.ConsonantSound(language, consonant)) == phonetics.Stop
}

func IsUnreleased(language, consonant string) bool {
	return phonetics.IsUnreleased(linguistics.ConsonantSound(language, consonant))
}
