package tts

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func pauseContext(cfg Config, profile languageProfile) plan.PauseContext {
	return plan.PauseContext{Enabled: cfg.PauseContext, Strength: cfg.PauseContextStrength, Inner: profile.InnerPauseFactors()}
}

func planConfig(cfg Config, profile languageProfile, predictions []prosody.Prediction) plan.Config {
	return plan.Config{
		PauseDurationSet: cfg.PauseDurationSet,
		MoraDurationMS:   cfg.MoraDurationMS,
		PauseDurationMS:  cfg.PauseDurationMS,
		PauseContext:     pauseContext(cfg, profile),
		MoraDurationsMS:  cfg.MoraDurationsMS,
		Predictions:      predictions,
		AliasPolicy:      cfg.AliasPolicy,
		Tone:             cfg.Tone,
		Color:            cfg.Color,
	}
}

func buildSynthesisPlan(cfg Config, profile languageProfile, utterance linguistics.Utterance, selections []voicebank.Selection, predictions []prosody.Prediction, metadataOnly bool) (*plan.Plan, bool, error) {
	morae := utterance.Morae
	singleCV := profile.SingleCV(selections)
	phoneWeights, phoneTimingSource := profile.PhoneTiming(cfg, morae, singleCV)
	if len(cfg.PitchFactors) > 0 {
		if len(cfg.PitchFactors) != len(morae) {
			return nil, false, fmt.Errorf("pitch factors: got %d values for %d morae", len(cfg.PitchFactors), len(morae))
		}
		if len(predictions) == 0 {
			predictions = make([]prosody.Prediction, len(morae))
			for i := range predictions {
				predictions[i].DurationFactor = 1
				predictions[i].EnergyFactor = 1
			}
		} else {
			// キャッシュ内の自動予測へ手動値を残さない。
			predictions = append([]prosody.Prediction(nil), predictions...)
		}
		for i, factor := range cfg.PitchFactors {
			if factor <= 0 {
				return nil, false, fmt.Errorf("pitch factors: value %d is %.4f, want positive", i, factor)
			}
			predictions[i].PitchFactor = factor
		}
	}
	phoneLengths, err := profile.PhoneLengthsMS(cfg, morae)
	if err != nil {
		return nil, false, err
	}
	// 短いモーラでは不要な原音解析を避ける。
	stretchAdapt := stretchAdaptEnabled(cfg) && profile.SupportsStretchAdapt()
	config := planConfig(cfg, profile, predictions)
	config.PhoneWeights, config.PhoneWeightsSource = phoneWeights, phoneTimingSource
	config.PhoneLengthsMS = phoneLengths
	config.SingleCV = singleCV
	config.StretchAdapt = stretchAdapt
	config.FitConsonants = linguistics.Approximate(utterance.Phonemizer)
	config.MetadataOnly = metadataOnly
	synthesisPlan, err := plan.Build(cfg.Voicebank, utterance.Reading, morae, selections, config)
	if err != nil {
		return nil, false, fmt.Errorf("build synthesis plan: %w", err)
	}
	if levels := profile.PhoneLevelsDB(cfg, morae); len(levels) == len(synthesisPlan.PhoneTimings) {
		for i, level := range levels {
			synthesisPlan.PhoneTimings[i].LevelDB = level
		}
	}
	if err := plan.ApplyUnitOverrides(synthesisPlan.Units, cfg.UnitOverrides); err != nil {
		return nil, false, fmt.Errorf("apply unit overrides: %w", err)
	}
	if err := plan.ValidatePlanDuration(synthesisPlan); err != nil {
		return nil, false, fmt.Errorf("validate synthesis plan: %w", err)
	}
	if synthesisPlan.DurationMS+cfg.ReleaseMS+cfg.LeadingPreutteranceMS > MaxOutputDurationMS {
		return nil, false, fmt.Errorf("synthesis duration exceeds %d ms", MaxOutputDurationMS)
	}
	synthesisPlan.Text = cfg.Text
	synthesisPlan.Language = utterance.Language
	synthesisPlan.Phonemizer = utterance.Phonemizer
	synthesisPlan.RequestedAliasPolicy = string(cfg.requestedAliasPolicy)
	synthesisPlan.CVVCTiming = cfg.CVVCTiming
	synthesisPlan.CVVCTransitionGain = cfg.CVVCTransitionGain
	synthesisPlan.CVVCPreBoundaryFade = cfg.CVVCPreBoundaryFade
	return synthesisPlan, stretchAdapt, nil
}
