package tts

import (
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
)

const (
	englishPitchOffsetCents         = 220
	englishSyllablePitchSmoothingMS = 40
)

func (p englishProfile) DefaultPitchCurve(cfg Config, synthesis *plan.Plan, durationMS float64) (*render.PitchCurve, error) {
	morae := synthesis.Morae
	if len(morae) == 0 || len(synthesis.MoraTimings) != len(morae) || durationMS <= 0 {
		return nil, nil
	}
	if cfg.NoDefaultPitch || cfg.IntonationStrength <= 0 {
		return nil, nil
	}
	model, err := phoneprosody.FromFile(p.Language(), cfg.ProsodyModelPath)
	if err != nil {
		return nil, err
	}
	phones, starts := englishTimedPhones(cfg, synthesis)
	smoothingMS := float64(englishSyllablePitchSmoothingMS)
	if isEnglishPhoneGranularity(morae) {
		smoothingMS = 0
	}
	cents := sentencePitchCents(model, phoneSentences(cfg.Text, morae, phones, starts), durationMS, smoothingMS)
	if cents == nil {
		return nil, nil
	}
	factor := cfg.IntonationStrength / settings.Number("intonation_strength")
	for t := range cents {
		cents[t] = cents[t]*factor + englishPitchOffsetCents*min(1, factor)
	}
	return &render.PitchCurve{FrameMS: phoneprosody.FrameMS, Cents: cents}, nil
}

func englishTimedPhones(cfg Config, synthesis *plan.Plan) ([]phoneprosody.Phone, []int) {
	phones, starts := englishPhones(cfg.Text, synthesis.Morae)
	if isEnglishPhoneGranularity(synthesis.Morae) {
		spreadPhones(phones, starts, synthesis.MoraTimings)
	} else {
		placePhones(phones, starts, synthesis)
	}
	return phones, starts
}
