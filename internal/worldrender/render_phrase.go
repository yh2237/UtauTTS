package worldrender

import "context"

type Request struct {
	WorldEnginePath string
	Phrase          Phrase
}

func (renderer *Renderer) RenderPhrase(ctx context.Context, req Request) ([]float64, error) {
	var state *rendererState
	if renderer != nil {
		state = renderer.state
	}
	return renderPhraseFloat64(ctx, req, state)
}

func renderPhraseFloat64(ctx context.Context, req Request, state *rendererState) ([]float64, error) {
	audio, _, err := renderManifest(ctx, newPhraseInput(req.WorldEnginePath, req.Phrase), state)
	if err != nil {
		return nil, err
	}
	channels := max(audio.channels, 1)
	result := make([]float64, len(audio.samples)/channels)
	for i := range result {
		for channel := range channels {
			result[i] += float64(audio.samples[i*channels+channel])
		}
		result[i] /= float64(channels)
	}
	return result, nil
}
