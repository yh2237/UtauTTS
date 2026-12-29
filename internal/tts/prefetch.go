package tts

import "github.com/yh2237/UtauTTS/internal/lifecycle"

func SynthesisSourcePaths(cfg Config) ([]string, error) {
	if scope := lifecycle.FromContext(cfg.Context); scope != nil {
		ctx, release, err := scope.Begin(cfg.Context)
		if err != nil {
			return nil, err
		}
		defer release()
		cfg.Context = ctx
	}
	cfg, utterance, err := prepareSynthesis(cfg)
	if err != nil {
		return nil, err
	}
	selection, err := selectionConfig(cfg, utterance)
	if err != nil {
		return nil, err
	}
	return cfg.Voicebank.CandidateSourcePaths(utterance.Morae, selection), nil
}
