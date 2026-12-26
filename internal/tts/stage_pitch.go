package tts

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
)

type synthesisPitch struct {
	Curve            *render.PitchCurve
	Automatic        *render.PitchCurve
	Apply            bool
	RendererStrength float64
}

// 自動輪郭に境界音調を加え、最後に手動補正を適用する。
func resolveSynthesisPitch(cfg Config, planned waveformPlan, utterance linguistics.Utterance) (synthesisPitch, error) {
	timings, durationMS := planned.timings(cfg, utterance)
	automatic := cfg.PitchCurve
	if automatic == nil && applyPitchEnabled(cfg) {
		curve, err := automaticPitchCurve(cfg, planned, utterance)
		if err != nil {
			return synthesisPitch{}, err
		}
		automatic = planned.profile.ApplyBoundaryTone(cfg, curve, finalPhraseEndMS(utterance.Morae, timings), finalPhraseIsQuestion(cfg.Text))
	}
	curve := automatic
	manual, mode, err := ResolveManualPitchCurve(cfg, utterance.Reading, utterance.Morae, timings, durationMS)
	if err != nil {
		return synthesisPitch{}, err
	}
	if manual != nil {
		curve = mergeManualPitchCurve(curve, manual, mode)
	}
	return synthesisPitch{Curve: curve, Automatic: automatic, Apply: applyPitchEnabled(cfg), RendererStrength: rendererIntonationStrength(cfg, automatic)}, nil
}

func automaticPitchCurve(cfg Config, planned waveformPlan, utterance linguistics.Utterance) (*render.PitchCurve, error) {
	timings, durationMS := planned.timings(cfg, utterance)
	question := finalPhraseIsQuestion(cfg.Text)
	if curve := f0HeadPitchCurve(cfg, planned.prosody, utterance.Morae, planned.features, timings, durationMS, planned.unifiedProsody(cfg, utterance, false).contour); curve != nil {
		return curve, nil
	}
	if shouldPredictFrameContour(cfg, planned.prosody) {
		if contour := planned.prosody.PredictFrameContour(utterance.Morae, planned.features, timings, durationMS, question); contour != nil {
			if curve := scaleAutomaticPitchCurve(&render.PitchCurve{FrameMS: contour.FrameMS, Cents: contour.Cents}, cfg.IntonationStrength); curve != nil {
				return curve, nil
			}
		}
	}
	return planned.profile.DefaultPitchCurve(cfg, utterance.Morae, timings, durationMS, question)
}

func applyPredictedEnergy(cfg Config, planned waveformPlan, utterance linguistics.Utterance) {
	if head := unifiedF0Head(planned.prosody); head != nil && planned.prosody.F0HeadEnergy && !cfg.ProsodyPitchOnly {
		planned.unifiedProsody(cfg, utterance, true).applyEnergy(head, planned.plan)
	}
}

func (p waveformPlan) timings(cfg Config, utterance linguistics.Utterance) ([]prosody.MoraTiming, float64) {
	return moraTimings(utterance.Morae, p.plan), p.plan.DurationMS + cfg.ReleaseMS
}

func (p waveformPlan) unifiedProsody(cfg Config, utterance linguistics.Utterance, includeEnergy bool) unifiedProsodyPrediction {
	timings, durationMS := p.timings(cfg, utterance)
	return predictUnifiedProsody(cfg.Context, unifiedF0Head(p.prosody), p.features, timings, durationMS, p.plan, finalPhraseIsQuestion(cfg.Text), includeEnergy)
}

// F0ヘッドの曲線へ強さ、基準モデルとの混合、高さの補正を適用する。
func f0HeadPitchCurve(cfg Config, loadedProsody *prosody.Model, morae []linguistics.Mora, prosodyFeatures []prosody.FeatureFrame, timings []prosody.MoraTiming, durationMS float64, contour *render.PitchCurve) *render.PitchCurve {
	if contour == nil {
		return nil
	}
	curve := scaleUnifiedPitchCurve(contour, loadedProsody.F0Head, cfg.IntonationStrength)
	if weight := loadedProsody.F0HeadBaseBlend; curve != nil && weight > 0 && shouldPredictFrameContour(cfg, loadedProsody) {
		if base := loadedProsody.PredictFrameContour(morae, prosodyFeatures, timings, durationMS, finalPhraseIsQuestion(cfg.Text)); base != nil {
			baseCurve := scaleAutomaticPitchCurve(&render.PitchCurve{FrameMS: base.FrameMS, Cents: base.Cents}, cfg.IntonationStrength)
			curve = blendPitchCurves(curve, baseCurve, weight)
		}
	}
	return offsetPitchCurve(curve, loadedProsody.F0HeadPitchOffsetCents)
}

func offsetPitchCurve(curve *render.PitchCurve, cents float64) *render.PitchCurve {
	if curve == nil || cents == 0 {
		return curve
	}
	result := &render.PitchCurve{FrameMS: curve.FrameMS, Cents: make([]float64, len(curve.Cents))}
	for index, value := range curve.Cents {
		result.Cents[index] = value + cents
	}
	return result
}

// resolveManualPitchCurveは手動ピッチを読み込み、検証して制限済みの補正曲線を返す。
func ResolveManualPitchCurve(cfg Config, reading string, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64) (*prosody.PitchContour, string, error) {
	manual := cfg.ManualPitch
	if manual == nil && cfg.ManualPitchPath != "" {
		loaded, err := prosody.LoadManualPitch(cfg.ManualPitchPath)
		if err != nil {
			return nil, "", fmt.Errorf("load manual pitch: %w", err)
		}
		manual = loaded
	}
	if manual == nil {
		return nil, "", nil
	}
	if err := manual.Validate(); err != nil {
		return nil, "", fmt.Errorf("validate manual pitch: %w", err)
	}
	if manual.Reading != "" && manual.Reading != reading {
		return nil, "", fmt.Errorf("manual pitch reading does not match synthesis reading")
	}
	contour, err := manual.Curve(morae, timings, durationMS)
	if err != nil {
		return nil, "", fmt.Errorf("build manual pitch curve: %w", err)
	}
	return constrainManualPitchContour(contour), manual.Mode, nil
}
