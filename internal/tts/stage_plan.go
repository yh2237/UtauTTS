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

func planConfig(cfg Config, profile languageProfile, u linguistics.Utterance, computed prosodyComputation) plan.Config {
	return plan.Config{
		PauseDurationSet: cfg.PauseDurationSet,
		MoraDurationMS:   cfg.MoraDurationMS,
		PauseDurationMS:  cfg.PauseDurationMS,
		PauseContext:     pauseContext(cfg, profile),
		MoraDurationsMS:  cfg.MoraDurationsMS,
		Predictions:      computed.predictions,
		PhoneLengthsMS:   computed.lengths,
		Placement:        profile.Placement(u),
		FitConsonants:    linguistics.Approximate(u.Phonemizer),
		ExtendToClosure:  profile.ExtendToClosure(),
		AliasPolicy:      cfg.AliasPolicy,
		Tone:             cfg.Tone,
		Color:            cfg.Color,
	}
}

func buildSynthesisPlan(cfg Config, profile languageProfile, utterance linguistics.Utterance, selections []voicebank.Selection, config plan.Config, metadataOnly bool) (*plan.Plan, bool, error) {
	morae := utterance.Morae
	predictions := config.Predictions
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
	config.Predictions = predictions
	config.SingleCV = config.Placement == plan.PlaceByMora && voicebank.IsSingleCVSelections(selections)
	stretchAdapt := config.Placement == plan.PlaceByMora && stretchAdaptEnabled(cfg)
	config.StretchAdapt = stretchAdapt
	config.MetadataOnly = metadataOnly
	synthesisPlan, err := plan.Build(cfg.Voicebank, utterance.Reading, morae, selections, config)
	if err != nil {
		return nil, false, fmt.Errorf("build synthesis plan: %w", err)
	}
	if config.Placement != plan.PlaceByMora {
		levels := profile.PhoneLevelsDB(cfg, morae)
		if len(levels) != 0 && len(levels) != len(synthesisPlan.PhoneTimings) {
			return nil, false, fmt.Errorf("got %d levels for %d phones", len(levels), len(synthesisPlan.PhoneTimings))
		}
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
