package base

import (
	"errors"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

type EnvelopeTarget func(*plan.Plan) spectralenvelope.Track

func (target EnvelopeTarget) forPlan(p *plan.Plan) *worldrender.EnvelopeTarget {
	if target == nil {
		return nil
	}
	result := &worldrender.EnvelopeTarget{Track: target(p)}
	for _, phone := range p.PhoneTimings {
		if stop, _ := phoneManner(phone.Symbol); stop {
			start := p.LeadingMarginMS + phone.StartMS
			result.Keep = append(result.Keep, spectralenvelope.Span{StartMS: start, EndMS: start + phone.DurationMS})
		}
	}
	return result
}

func MeasureEnvelope(renderer Renderer, p *plan.Plan, cfg Config) (spectralenvelope.Track, error) {
	engine, ok := renderer.(WorldRenderer)
	if !ok {
		return spectralenvelope.Track{}, errors.New("renderer does not use spectral envelopes")
	}
	if err := checkPlan(p, cfg); err != nil {
		return spectralenvelope.Track{}, err
	}
	phrase, err := prepareWorld(p, cfg)
	if err != nil {
		return spectralenvelope.Track{}, err
	}
	return engine.Envelope(phrase, cfg.worldConfig())
}
