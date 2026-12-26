package tts

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/acousticmodel"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

var englishAdaptationTexts = []string{
	"My father took the young children to a quiet beach this morning.",
	"She always keeps a few good books beside the yellow couch.",
	"The judge gave both boys a choice between work and school.",
	"We heard a strange noise coming from the engine room.",
	"Put the fresh vegetables and rice in the large brown bowl.",
	"He usually enjoys his coffee with sugar and a thick piece of toast.",
	"Nothing could stop the huge ship from crossing the open ocean.",
	"Ask your mother whether they should visit the zoo on Thursday.",
	"Our teacher wrote the wrong date at the top of the page.",
	"The long road up the hill was covered with deep snow.",
	"Leave the measure of pleasure to those who have the time.",
	"Jack fixed the loud clock while Beth washed the dirty cups.",
}

func (englishProfile) EnvelopeTarget(cfg Config) (render.EnvelopeTarget, error) {
	model, err := acousticmodel.FromFile(linguistics.LanguageEnglish, cfg.AcousticModelPath)
	if err != nil {
		return nil, fmt.Errorf("load acoustic model: %w", err)
	}
	adaptation, err := resolveVoiceAdaptation(cfg, model, englishAdaptationTexts)
	if err != nil {
		return nil, err
	}
	return func(p *plan.Plan, leadingMS float64) *spectralenvelope.Target {
		phones := englishAcousticPhones(p, leadingMS)
		return &spectralenvelope.Target{Track: model.Envelope(phones, adaptation), Phones: englishEnvelopePhones(phones), Approximate: linguistics.Approximate(p.Phonemizer)}
	}, nil
}

func englishAcousticPhones(p *plan.Plan, leadingMS float64) []acousticmodel.Phone {
	phones := make([]acousticmodel.Phone, len(p.PhoneTimings))
	for i, timing := range p.PhoneTimings {
		mora, start := p.Morae[timing.Position], leadingMS+timing.StartMS
		symbol := englishPhoneSymbol(timing.Symbol)
		phones[i] = acousticmodel.Phone{
			Symbol: symbol, Role: timing.Role, Stress: mora.Stress, Word: mora.WordIndex, Voiced: !isVoiceless(linguistics.LanguageEnglish, symbol),
			StartMS: start, EndMS: start + timing.DurationMS,
		}
	}
	return phones
}

func englishEnvelopePhones(phones []acousticmodel.Phone) []spectralenvelope.Phone {
	result := make([]spectralenvelope.Phone, len(phones))
	for i, phone := range phones {
		result[i] = spectralenvelope.Phone{
			StartMS: phone.StartMS, EndMS: phone.EndMS, Manner: envelopeManner(linguistics.LanguageEnglish, phone.Symbol), Voiced: phone.Voiced, Loudness: englishPhoneLoudness[phone.Symbol],
		}
	}
	return result
}
