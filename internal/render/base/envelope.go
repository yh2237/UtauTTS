package base

import (
	"errors"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

type EnvelopeTarget func(p *plan.Plan, leadingMS float64) *spectralenvelope.Target

func MeasureEnvelopes(renderer Renderer, plans []*plan.Plan, cfg Config) ([]spectralenvelope.Track, error) {
	engine, ok := renderer.(WorldRenderer)
	if !ok {
		return nil, errors.New("renderer does not use spectral envelopes")
	}
	phrases := make([]*WorldPhrase, len(plans))
	for i, p := range plans {
		if err := checkPlan(p, cfg); err != nil {
			return nil, err
		}
		phrase, err := prepareWorld(p, cfg, constantPitches)
		if err != nil {
			return nil, err
		}
		phrases[i] = phrase
	}
	return engine.Envelopes(phrases, cfg.worldConfig())
}

func constantPitches(p *plan.Plan, cache *SourceCache) ([]float64, int, error) {
	pitches, rate := make([]float64, len(p.Units)), 0
	for i, unit := range p.Units {
		pitches[i] = fallbackPitchHz
		if rate > 0 || unit.Silent || unit.Role == "transition" {
			continue
		}
		mono, err := cache.LoadMono(unit.Source)
		if err != nil {
			return nil, 0, err
		}
		rate = mono.SampleRate
	}
	return pitches, rate, nil
}
