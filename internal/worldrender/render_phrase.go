package worldrender

import "context"

type Request struct {
	WorldEnginePath string
	Phrase          Phrase
}

// RenderPhrase draws a phrase and returns normalized floating point samples.
func RenderPhrase(ctx context.Context, req Request) ([]float64, error) {
	return renderPhraseFloat64(ctx, req, nil)
}

// RenderPhrase draws a phrase reusing the renderer's loaded WORLD engine and unit feature cache.
func (renderer *Renderer) RenderPhrase(ctx context.Context, req Request) ([]float64, error) {
	var state *rendererState
	if renderer != nil {
		state = renderer.state
	}
	return renderPhraseFloat64(ctx, req, state)
}

func renderPhraseFloat64(ctx context.Context, req Request, state *rendererState) ([]float64, error) {
	input := phraseInput{
		WorldEnginePath: req.WorldEnginePath, SampleRate: req.Phrase.SampleRate,
		F0Curve: req.Phrase.F0Curve, Units: req.Phrase.Units, Flags: req.Phrase.Flags,
		timingWarp: timingWarpFromJob(req.Phrase.TimingWarp),
	}
	samples, _, err := renderManifest(ctx, input, state)
	if err != nil {
		return nil, err
	}
	result := make([]float64, len(samples))
	for i, sample := range samples {
		result[i] = float64(sample)
	}
	return result, nil
}
