package base

import (
	"errors"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

type EnvelopeTarget func(p *plan.Plan, leadingMS float64) *spectralenvelope.Target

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
