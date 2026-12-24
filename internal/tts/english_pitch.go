package tts

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
)

const (
	englishPitchOffsetCents         = 220
	englishSyllablePitchSmoothingMS = 40
)

func englishPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64) (*render.PitchCurve, error) {
	if cfg.NoDefaultPitch || cfg.IntonationStrength <= 0 {
		return nil, nil
	}
	if cfg.ProsodyModel != nil && !cfg.ProsodyModel.SupportsLanguage(linguistics.LanguageEnglish) {
		language := cfg.ProsodyModel.Language
		if language == "" {
			language = linguistics.LanguageJapanese
		}
		return nil, fmt.Errorf("prosody model %q supports language %q, not %q", cfg.ProsodyModel.ID, language, linguistics.LanguageEnglish)
	}
	if path := cfg.ProsodyModelPath; path != "" && !strings.EqualFold(filepath.Ext(path), ".safetensors") {
		return nil, fmt.Errorf("prosody model %q is not an English prosody model", path)
	}
	model, err := englishProsodyModel(cfg)
	if err != nil {
		return nil, err
	}
	phones, starts, err := englishTimedPhones(cfg, morae, timings)
	if err != nil {
		return nil, err
	}
	cents := make([]float64, int(math.Ceil(durationMS/phoneprosody.FrameMS))+1)
	written := make([]bool, len(cents))
	for _, sentence := range englishSentences(cfg.Text, morae, phones, starts) {
		offset := sentence.Phones[0].StartMS
		for i := range sentence.Phones {
			sentence.Phones[i].StartMS -= offset
			sentence.Phones[i].EndMS -= offset
		}
		values := model.Cents(sentence.Sentence)
		if !isEnglishPhoneGranularity(morae) {
			speech := make([]bool, len(values))
			for _, phone := range sentence.Phones {
				first, end := int(math.Round(phone.StartMS/phoneprosody.FrameMS)), int(math.Round(phone.EndMS/phoneprosody.FrameMS))
				for t := max(0, first); !phone.Pause && t < min(len(values), end); t++ {
					speech[t] = true
				}
			}
			values = prosody.SmoothPitchPhrases(values, speech, phoneprosody.FrameMS, englishSyllablePitchSmoothingMS)
		}
		first := int(math.Round(offset / phoneprosody.FrameMS))
		for t, value := range values {
			if index := first + t; index >= 0 && index < len(cents) {
				cents[index], written[index] = value, true
			}
		}
	}
	last := -1
	for t := range cents {
		if written[t] {
			if last < 0 {
				for i := range t {
					cents[i] = cents[t]
				}
			}
			last = t
		} else if last >= 0 {
			cents[t] = cents[last]
		}
	}
	if last < 0 {
		return nil, nil
	}
	factor := cfg.IntonationStrength / settings.Number("intonation_strength")
	for t := range cents {
		cents[t] = cents[t]*factor + englishPitchOffsetCents*min(1, factor)
	}
	return &render.PitchCurve{FrameMS: phoneprosody.FrameMS, Cents: cents}, nil
}

func englishTimedPhones(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming) ([]phoneprosody.Phone, []int, error) {
	phones, starts := englishPhones(cfg.Text, morae)
	for i, timing := range timings {
		for j := starts[i]; j < starts[i+1]; j++ {
			phones[j].StartMS, phones[j].EndMS = timing.StartMS, timing.StartMS+timing.DurationMS
		}
	}
	if isEnglishPhoneGranularity(morae) {
		return phones, starts, nil
	}
	lengths, err := (englishProfile{}).PhoneLengthsMS(cfg, morae)
	if err != nil {
		return nil, nil, err
	}
	j := 0
	for _, timing := range plan.VowelAlignedPhones(morae, lengths, timings) {
		for phones[j].Pause {
			j++
		}
		phones[j].StartMS, phones[j].EndMS = timing.StartMS, timing.StartMS+timing.DurationMS
		j++
	}
	for j := range phones[:len(phones)-1] {
		if phones[j].Pause {
			phones[j].EndMS = phones[j+1].StartMS
		}
	}
	return phones, starts, nil
}
