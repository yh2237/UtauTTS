package tts

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
)

// 波形合成での言語固有の韻律・音素長処理をまとめる。G2Pとエイリアス解決は別層が担当する。
type languageProfile interface {
	Language() string
	Placement(u linguistics.Utterance) plan.Placement
	ExtendToClosure() bool
	// InnerPauseFactorsは文の途中の休止の倍率を種類ごとに返す。ない種類は共通の倍率を使う。
	InnerPauseFactors() map[string]float64
	PhoneLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error)
	PhoneLevelsDB(cfg Config, morae []linguistics.Mora) []float64
	AdjustPredictions(cfg Config, model *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, features []prosody.FeatureFrame, lengths [][]float64) []prosody.Prediction
	DefaultPitchCurve(cfg Config, p *plan.Plan, durationMS float64) (*render.PitchCurve, error)
	ApplyBoundaryTone(cfg Config, curve *render.PitchCurve, durationMS float64, question bool) *render.PitchCurve
	EnvelopeTarget(cfg Config) (render.EnvelopeTarget, error)
	TimingTarget(cfg Config) (render.TimingTarget, error)
	PitchDetails(cfg Config, synthesisPlan *plan.Plan) []render.PitchDetail
}

var languageProfiles = map[string]languageProfile{
	linguistics.LanguageJapanese:   japaneseProfile{},
	linguistics.LanguageEnglish:    englishProfile{},
	linguistics.LanguageChinese:    chineseProfile{defaultWaveformProfile{language: linguistics.LanguageChinese}},
	linguistics.LanguageSpanish:    spanishProfile,
	linguistics.LanguagePortuguese: portugueseProfile,
}

func languageProfileFor(language string) languageProfile {
	code := linguistics.NormalizeLanguage(language)
	if profile := languageProfiles[code]; profile != nil {
		return profile
	}
	if phoneprosody.Supports(code) {
		return syllableProfile{defaultWaveformProfile: defaultWaveformProfile{language: code}}
	}
	return defaultWaveformProfile{language: code}
}

type defaultWaveformProfile struct {
	language string
}

func (p defaultWaveformProfile) Language() string { return p.language }

func (defaultWaveformProfile) Placement(linguistics.Utterance) plan.Placement {
	return plan.PlaceByPhoneSpan
}

func (defaultWaveformProfile) ExtendToClosure() bool { return false }

func (defaultWaveformProfile) InnerPauseFactors() map[string]float64 { return nil }

func (defaultWaveformProfile) PhoneLengthsMS(_ Config, morae []linguistics.Mora) ([][]float64, error) {
	lengths := make([][]float64, len(morae))
	for i, m := range morae {
		if !m.Pause {
			lengths[i] = linguistics.PhoneSpans(m.Phones, plan.DefaultMoraDurationMS)
		}
	}
	return lengths, nil
}

func (defaultWaveformProfile) PhoneLevelsDB(Config, []linguistics.Mora) []float64 { return nil }

func (defaultWaveformProfile) AdjustPredictions(_ Config, _ *prosody.Model, _ []linguistics.Mora, predictions []prosody.Prediction, _ []prosody.FeatureFrame, _ [][]float64) []prosody.Prediction {
	return predictions
}

func (defaultWaveformProfile) DefaultPitchCurve(_ Config, _ *plan.Plan, _ float64) (*render.PitchCurve, error) {
	return nil, nil
}

func (defaultWaveformProfile) ApplyBoundaryTone(_ Config, curve *render.PitchCurve, _ float64, _ bool) *render.PitchCurve {
	return curve
}

func (defaultWaveformProfile) EnvelopeTarget(Config) (render.EnvelopeTarget, error) { return nil, nil }

func (defaultWaveformProfile) TimingTarget(Config) (render.TimingTarget, error) { return nil, nil }

func (defaultWaveformProfile) PitchDetails(Config, *plan.Plan) []render.PitchDetail { return nil }

func predictMorae(cfg Config, profile languageProfile, model *prosody.Model, morae []linguistics.Mora, features []prosody.FeatureFrame) (prosodyComputation, error) {
	var predictions []prosody.Prediction
	if model != nil {
		if model.RequiresExternalFeatures() && len(features) != len(morae) {
			return prosodyComputation{}, fmt.Errorf("prosody model %d/%s requires %d mora-level accent feature frames, got %d", model.Version, model.Mode, len(morae), len(features))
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
	lengths, err := profile.PhoneLengthsMS(cfg, morae)
	if err != nil {
		return prosodyComputation{}, err
	}
	predictions = profile.AdjustPredictions(cfg, model, morae, predictions, features, lengths)
	if cfg.MoraDurationMS > 0 {
		scale := cfg.MoraDurationMS / plan.DefaultMoraDurationMS
		for _, row := range lengths {
			for i := range row {
				row[i] *= scale
			}
		}
	}
	return prosodyComputation{morae: morae, features: features, predictions: predictions, lengths: lengths}, nil
}

func resolveProsodyModelForProfile(cfg Config, profile languageProfile) (*prosody.Model, error) {
	if cfg.ProsodyModel == nil && strings.EqualFold(filepath.Ext(cfg.ProsodyModelPath), ".safetensors") {
		_, err := phoneprosody.FromFile(profile.Language(), cfg.ProsodyModelPath)
		return nil, err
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
