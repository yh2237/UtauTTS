package tts

import (
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/speechtimeline"
	"github.com/yh2237/UtauTTS/internal/speechtiming"
)

func (japaneseProfile) TimingTarget(cfg Config) (render.TimingTarget, error) {
	if !cfg.TimingWarp || linguistics.Approximate(cfg.Phonemizer) {
		return nil, nil
	}
	model, err := speechtiming.FromFile(linguistics.LanguageJapanese, cfg.TimingModelPath)
	if err != nil {
		return nil, fmt.Errorf("load timing warp model: %w", err)
	}
	return func(p *plan.Plan, phrase *render.RenderPhrase, frames int) *render.TimingWarp {
		preutterancesMS := make([]float64, len(phrase.Phones))
		for i, phone := range phrase.Phones {
			preutterancesMS[i] = phone.Timing.PreutteranceMS
		}
		return &render.TimingWarp{Model: model, Timeline: speechtimeline.PhoneTimelineWithSilentGaps(japaneseMorae(p, preutterancesMS), phrase.LeadingMS, frames)}
	}, nil
}

func japaneseMorae(p *plan.Plan, preutterancesMS []float64) []speechtiming.Mora {
	if preutterancesMS == nil && len(p.MoraTimings) > 0 {
		var morae []speechtiming.Mora
		for i, mora := range p.Morae {
			if timing := p.MoraTimings[i]; !mora.Pause {
				morae = append(morae, speechtiming.Mora{Text: mora.Text, NoteStartMS: timing.StartMS, DurationMS: timing.DurationMS})
			}
		}
		return morae
	}
	transition := map[int]float64{}
	for _, unit := range p.Units {
		if unit.Role == "transition" && !unit.Silent {
			transition[unit.Position] = unit.DurationMS
		}
	}
	var morae []speechtiming.Mora
	for i, unit := range p.Units {
		if unit.Role != "mora" || unit.Mora == "" {
			continue
		}
		// 録音のない促音も閉鎖としてモデルへ渡す。それ以外の無音は空白のsilになる。
		if unit.Silent && (unit.Position < 0 || unit.Position >= len(p.Morae) || p.Morae[unit.Position].Vowel != "cl") {
			continue
		}
		consonantMS := transition[unit.Position]
		if i < len(preutterancesMS) {
			consonantMS = math.Max(consonantMS, preutterancesMS[i])
		}
		morae = append(morae, speechtiming.Mora{Text: unit.Mora, NoteStartMS: unit.NoteStartMS, DurationMS: unit.DurationMS, EffectivePreutteranceMS: consonantMS})
	}
	return morae
}
