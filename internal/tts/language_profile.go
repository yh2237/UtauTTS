package tts

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/safetensors"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

// 波形合成での言語固有の韻律・音素長処理をまとめる。G2Pとエイリアス解決は別層が担当する。
type languageProfile interface {
	Language() string
	SupportsStretchAdapt() bool
	LevelsSourcePitch() bool
	SingleCV(selections []voicebank.Selection) bool
	// InnerPauseFactorsは文の途中の休止の倍率を種類ごとに返す。ない種類は共通の倍率を使う。
	InnerPauseFactors() map[string]float64
	// 無効時はnilを返す。
	PhoneTiming(cfg Config, morae []linguistics.Mora, singleCV bool) ([][]float64, string)
	PhoneLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error)
	PhoneLevelsDB(cfg Config, morae []linguistics.Mora) []float64
	AdjustPredictions(cfg Config, model *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, features []prosody.FeatureFrame) ([]prosody.Prediction, error)
	DefaultPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, question bool) (*render.PitchCurve, error)
	ApplyBoundaryTone(cfg Config, curve *render.PitchCurve, durationMS float64, question bool) *render.PitchCurve
	EnvelopeTarget(cfg Config) (render.EnvelopeTarget, error)
	TimingTarget(cfg Config) (render.TimingTarget, error)
	PitchDetails(cfg Config, synthesisPlan *plan.Plan) []render.PitchDetail
}

func languageProfileFor(language string) languageProfile {
	normalized := linguistics.NormalizeLanguage(language)
	switch normalized {
	case linguistics.LanguageJapanese:
		return japaneseProfile{}
	case linguistics.LanguageEnglish:
		return englishProfile{}
	case linguistics.LanguageChinese:
		return chineseProfile{defaultWaveformProfile{language: normalized}}
	case linguistics.LanguageSpanish:
		return spanishProfile
	case linguistics.LanguagePortuguese:
		return portugueseProfile
	default:
		return defaultWaveformProfile{language: normalized}
	}
}

type defaultWaveformProfile struct {
	language string
}

func (p defaultWaveformProfile) Language() string { return p.language }

func (defaultWaveformProfile) SupportsStretchAdapt() bool { return false }

func (defaultWaveformProfile) LevelsSourcePitch() bool { return false }

func (defaultWaveformProfile) SingleCV(selections []voicebank.Selection) bool {
	return voicebank.IsSingleCVSelections(selections)
}

func (defaultWaveformProfile) InnerPauseFactors() map[string]float64 { return nil }

func (defaultWaveformProfile) PhoneTiming(Config, []linguistics.Mora, bool) ([][]float64, string) {
	return nil, ""
}

func (defaultWaveformProfile) PhoneLengthsMS(Config, []linguistics.Mora) ([][]float64, error) {
	return nil, nil
}

func (defaultWaveformProfile) PhoneLevelsDB(Config, []linguistics.Mora) []float64 { return nil }

func (defaultWaveformProfile) AdjustPredictions(_ Config, _ *prosody.Model, _ []linguistics.Mora, predictions []prosody.Prediction, _ []prosody.FeatureFrame) ([]prosody.Prediction, error) {
	return predictions, nil
}

func (defaultWaveformProfile) DefaultPitchCurve(_ Config, _ []linguistics.Mora, _ []prosody.MoraTiming, _ float64, _ bool) (*render.PitchCurve, error) {
	return nil, nil
}

func (defaultWaveformProfile) ApplyBoundaryTone(_ Config, curve *render.PitchCurve, _ float64, _ bool) *render.PitchCurve {
	return curve
}

func (defaultWaveformProfile) EnvelopeTarget(Config) (render.EnvelopeTarget, error) { return nil, nil }

func (defaultWaveformProfile) TimingTarget(Config) (render.TimingTarget, error) { return nil, nil }

func (defaultWaveformProfile) PitchDetails(Config, *plan.Plan) []render.PitchDetail { return nil }

func predictMorae(cfg Config, profile languageProfile, model *prosody.Model, morae []linguistics.Mora, features []prosody.FeatureFrame) ([]prosody.Prediction, error) {
	var predictions []prosody.Prediction
	if model != nil {
		if model.RequiresExternalFeatures() && len(features) != len(morae) {
			return nil, fmt.Errorf("prosody model %d/%s requires %d mora-level accent feature frames, got %d", model.Version, model.Mode, len(morae), len(features))
		}
		predictions = model.PredictMorae(morae, features, finalPhraseIsQuestion(cfg.Text))
		if cfg.ProsodyPitchOnly {
			for i := range predictions {
				predictions[i].DurationMS = 0
				predictions[i].DurationFactor = 1
				predictions[i].EnergyFactor = 1
			}
		}
	}
	return profile.AdjustPredictions(cfg, model, morae, predictions, features)
}

func resolveProsodyModelForProfile(cfg Config, profile languageProfile) (*prosody.Model, error) {
	if cfg.ProsodyModel == nil && strings.EqualFold(filepath.Ext(cfg.ProsodyModelPath), ".safetensors") {
		if strings.TrimSpace(cfg.ProsodyModelPath) == "" {
			return nil, nil
		}
		metadata, err := safetensors.ReadMetadata(cfg.ProsodyModelPath)
		if err != nil {
			return nil, fmt.Errorf("load prosody model %q: %w", cfg.ProsodyModelPath, err)
		}
		if kind := strings.TrimSpace(metadata["kind"]); kind != "" && kind != "prosody" {
			return nil, fmt.Errorf("model %q is a %s model, not a prosody model", cfg.ProsodyModelPath, kind)
		}
		modelLanguage := linguistics.NormalizeLanguage(metadata["language"])
		if modelLanguage != profile.Language() {
			return nil, fmt.Errorf("prosody model %q supports language %q, not %q", cfg.ProsodyModelPath, modelLanguage, profile.Language())
		}
		return nil, nil
	}
	model, err := resolveProsodyModel(cfg)
	if err != nil || model == nil {
		return model, err
	}
	if !model.SupportsLanguage(profile.Language()) {
		language := strings.TrimSpace(model.Language)
		if language == "" {
			language = linguistics.LanguageJapanese
		}
		name := strings.TrimSpace(model.ID)
		if name == "" {
			name = cfg.ProsodyModelPath
		}
		return nil, fmt.Errorf("prosody model %q supports language %q, not %q", name, language, profile.Language())
	}
	return model, nil
}
