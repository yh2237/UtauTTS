package tts

import (
	"fmt"
	"math"
	"time"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonemizer"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

// waveformMethodは、音源の原音をつないで合成する方式。
type waveformMethod struct{}

func init() { RegisterMethod(MethodWaveformSynthesis, waveformMethod{}) }

func (waveformMethod) Languages() []string { return phonemizer.Languages() }

type waveformPlan struct {
	plan         *plan.Plan
	profile      languageProfile
	prosody      *prosody.Model
	features     []prosody.FeatureFrame
	stretchAdapt bool
}

func planWaveform(cfg Config, utterance linguistics.Utterance) (waveformPlan, error) {
	start := time.Now()
	bank := cfg.Voicebank
	result := waveformPlan{profile: languageProfileFor(utterance.Language)}
	ph, err := phonemizer.Resolve(utterance.Phonemizer)
	if err != nil {
		return result, fmt.Errorf("language %q does not support method %q: %w", utterance.Language, MethodWaveformSynthesis, err)
	}
	aliases, err := ph.Aliases(utterance, bank.AliasConfig(cfg.Tone, cfg.Color))
	if err != nil {
		return result, fmt.Errorf("phonemize aliases: %w", err)
	}
	reading, morae := utterance.Reading, utterance.Morae
	traceMark(&start, "phonemize")
	result.prosody, err = resolveProsodyModelForProfile(cfg, result.profile)
	if err != nil {
		return result, fmt.Errorf("load prosody model: %w", err)
	}
	traceMark(&start, "prosodyModel")
	features, predictions, err := resolveProsodyComputation(cfg, result.profile, result.prosody, morae, reading)
	if err != nil {
		return result, err
	}
	result.features = features
	traceMark(&start, "prosody")
	selections, err := bank.ResolveWithConfig(morae, voicebank.ResolveConfig{
		MetadataOnly: settings.NormalizeRenderer(cfg.Renderer) == render.RendererClassic,
		Tone:         cfg.Tone, Color: cfg.Color, AliasPolicy: cfg.AliasPolicy, Aliases: aliases,
	})
	if err != nil {
		return result, fmt.Errorf("resolve voicebank units: %w", err)
	}
	traceMark(&start, "select")
	result.plan, result.stretchAdapt, err = buildSynthesisPlan(cfg, result.profile, bank, reading, utterance.Language, utterance.Phonemizer, morae, selections, predictions, cfg.requestedAliasPolicy)
	traceMark(&start, "plan")
	return result, err
}

func previewSynthesisPlan(cfg Config, profile languageProfile, utterance linguistics.Utterance, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, predictions []prosody.Prediction) *plan.Plan {
	fallback := previewPlan(morae, timings, durationMS)
	bank := cfg.Voicebank
	if bank == nil {
		return fallback
	}
	previewConfig := cfg
	if err := applyAliasProfileForLanguage(bank, &previewConfig, utterance.Language); err != nil {
		return fallback
	}
	ph, err := phonemizer.Resolve(utterance.Phonemizer)
	if err != nil {
		return fallback
	}
	aliases, err := ph.Aliases(utterance, bank.AliasConfig(cfg.Tone, cfg.Color))
	if err != nil {
		return fallback
	}
	selections, err := bank.ResolveWithConfig(morae, voicebank.ResolveConfig{
		MetadataOnly: true, Tone: cfg.Tone, Color: cfg.Color, AliasPolicy: previewConfig.AliasPolicy, Aliases: aliases,
	})
	if err != nil {
		return fallback
	}
	durations := make([]float64, len(timings))
	for index, timing := range timings {
		durations[index] = timing.DurationMS
	}
	planned, err := plan.Build(bank, utterance.Reading, morae, selections, plan.Config{
		PauseDurationSet: cfg.PauseDurationSet,
		MoraDurationMS:   cfg.MoraDurationMS,
		PauseDurationMS:  cfg.PauseDurationMS,
		PauseContext:     pauseContext(cfg, profile),
		MoraDurationsMS:  durations,
		Predictions:      predictions,
		Tone:             cfg.Tone,
		Color:            cfg.Color,
		AliasPolicy:      previewConfig.AliasPolicy,
		MetadataOnly:     true,
		SingleCV:         profile.SingleCV(selections),
	})
	if err != nil {
		return fallback
	}
	return planned
}

func waveformProsodyModelApplied(cfg Config, profile languageProfile, model *prosody.Model) bool {
	if model != nil {
		return true
	}
	return phoneprosody.Supports(profile.Language()) && !cfg.NoDefaultPitch &&
		applyPitchEnabled(cfg) && cfg.IntonationStrength > 0 && cfg.PitchCurve == nil
}

func envelopeTarget(cfg Config, profile languageProfile) (render.EnvelopeTarget, error) {
	if !cfg.PronunciationCorrection {
		return nil, nil
	}
	target, err := profile.EnvelopeTarget(cfg)
	if err == nil {
		return target, nil
	}
	if canceled := synthesisContextError(cfg.Context); canceled != nil {
		return nil, canceled
	}
	if cfg.Logf != nil {
		cfg.Logf(fmt.Sprintf("発音を補正できませんでした: %v", err))
	}
	return nil, nil
}

func (waveformMethod) Synthesize(cfg Config, utterance linguistics.Utterance) (*Result, error) {
	planned, err := planWaveform(cfg, utterance)
	if err != nil {
		return nil, err
	}
	synthesisPlan, profile, morae := planned.plan, planned.profile, utterance.Morae
	start := time.Now()
	pitch, err := resolveSynthesisPitch(cfg, profile, planned.prosody, morae, planned.features, utterance.Reading, utterance.Language, synthesisPlan)
	if err != nil {
		return nil, err
	}
	traceMark(&start, "pitch")
	target, err := envelopeTarget(cfg, profile)
	if err != nil {
		return nil, err
	}
	traceMark(&start, "envelopeTarget")
	timing, err := profile.TimingTarget(cfg)
	if err != nil {
		return nil, err
	}
	rendered, err := render.RenderWithReport(synthesisPlan, render.Config{
		RenderSettings:        cfg.RenderSettings,
		Renderers:             cfg.Renderers,
		Classic:               cfg.Classic,
		Context:               cfg.Context,
		WorldEnginePath:       cfg.WorldEnginePath,
		ReleaseMS:             cfg.ReleaseMS,
		ReleaseSet:            cfg.ReleaseSet,
		LeadingPreutteranceMS: cfg.LeadingPreutteranceMS,
		IntonationStrength:    pitch.RendererStrength,
		ApplyPitch:            pitch.Apply,
		LevelSourcePitch:      pitch.Apply && profile.LevelsSourcePitch(),
		PitchCurve:            pitch.Curve,
		PitchDetails:          profile.PitchDetails(cfg, synthesisPlan),
		StretchAdapt:          planned.stretchAdapt,
		StretchAdaptStrength:  cfg.StretchAdaptStrength,
		EnvelopeTarget:        target,
		TimingTarget:          timing,
	})
	if err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}
	traceMark(&start, "render")
	pcm := rendered.Audio
	timings := moraTimings(morae, synthesisPlan)
	moraDurations := make([]float64, len(timings))
	moraPositions := make([]float64, len(timings))
	pitchPoints := make([]float64, len(timings))
	for index, timing := range timings {
		moraDurations[index] = timing.DurationMS
		moraPositions[index] = timing.StartMS + timing.DurationMS/2
		if pitch.Automatic != nil && !morae[index].Pause {
			pitchPoints[index] = pitchCurveCentsAt(pitch.Automatic, moraPositions[index])
		}
	}
	return &Result{
		Voicebank:           cfg.Voicebank,
		Plan:                synthesisPlan,
		Audio:               pcm,
		RenderReport:        &rendered.Report,
		MoraDurationsMS:     moraDurations,
		MoraPositionsMS:     moraPositions,
		PitchPoints:         pitchPoints,
		ProsodyModelApplied: waveformProsodyModelApplied(cfg, planned.profile, planned.prosody),
	}, nil
}

func (waveformMethod) PredictProsody(cfg Config, utterance linguistics.Utterance) (*ProsodyPreview, error) {
	if _, err := phonemizer.Resolve(utterance.Phonemizer); err != nil {
		return nil, fmt.Errorf("language %q does not support method %q: %w", utterance.Language, MethodWaveformSynthesis, err)
	}
	language, reading, morae := utterance.Language, utterance.Reading, utterance.Morae
	profile := languageProfileFor(language)
	loadedProsody, err := resolveProsodyModelForProfile(cfg, profile)
	if err != nil {
		return nil, fmt.Errorf("load prosody model: %w", err)
	}

	cfg.Phonemizer = utterance.Phonemizer
	prosodyFeatures, predictions, err := resolveProsodyComputation(cfg, profile, loadedProsody, morae, reading)
	if err != nil {
		return nil, err
	}
	timings := make([]prosody.MoraTiming, len(morae))
	result := &ProsodyPreview{
		Reading: reading, Morae: append([]linguistics.Mora(nil), morae...),
		Features:            append([]prosody.FeatureFrame(nil), prosodyFeatures...),
		MoraDurationsMS:     make([]float64, len(morae)),
		MoraPositionsMS:     make([]float64, len(morae)),
		PitchPoints:         make([]float64, len(morae)),
		ProsodyModelApplied: waveformProsodyModelApplied(cfg, profile, loadedProsody),
	}
	pauses := pauseContext(cfg, profile)
	cursor := 0.0
	for index, mora := range morae {
		duration, manuallySet := plan.ConfiguredMoraDuration(index, cfg.MoraDurationsMS)
		if !manuallySet {
			var prediction prosody.Prediction
			if index < len(predictions) {
				prediction = predictions[index]
			}
			if mora.Pause {
				duration = plan.PredictedDuration(cfg.PauseDurationMS*pauses.Factor(morae, index), prediction)
			} else {
				duration = plan.PredictedDuration(cfg.MoraDurationMS*mora.LengthScale(), prediction)
			}
		}
		duration = math.Max(0, duration)
		timings[index] = prosody.MoraTiming{StartMS: cursor, DurationMS: duration}
		result.MoraDurationsMS[index] = duration
		result.MoraPositionsMS[index] = cursor + duration/2
		cursor += duration
	}

	totalDurationMS := cursor + cfg.ReleaseMS
	if applyPitchEnabled(cfg) {
		if cfg.PitchCurve != nil {
			result.FramePitchCurve = &render.PitchCurve{FrameMS: cfg.PitchCurve.FrameMS, Cents: append([]float64(nil), cfg.PitchCurve.Cents...)}
		}
		if result.FramePitchCurve == nil {
			preview := previewPlan(morae, timings, cursor)
			if linguistics.NormalizeLanguage(language) == linguistics.LanguageJapanese {
				preview = previewSynthesisPlan(cfg, profile, utterance, morae, timings, cursor, predictions)
			}
			unified := predictUnifiedProsody(cfg.Context, unifiedF0Head(loadedProsody), language, prosodyFeatures, timings, totalDurationMS, preview, finalPhraseIsQuestion(cfg.Text), false)
			result.FramePitchCurve = f0HeadPitchCurve(cfg, loadedProsody, morae, prosodyFeatures, timings, totalDurationMS, unified.contour)
		}
		if result.FramePitchCurve == nil && shouldPredictFrameContour(cfg, loadedProsody) {
			question := finalPhraseIsQuestion(cfg.Text)
			if contour := loadedProsody.PredictFrameContour(morae, prosodyFeatures, timings, totalDurationMS, question); contour != nil {
				result.FramePitchCurve = scaleAutomaticPitchCurve(&render.PitchCurve{FrameMS: contour.FrameMS, Cents: contour.Cents}, cfg.IntonationStrength)
			}
		}
		if result.FramePitchCurve == nil {
			curve, err := profile.DefaultPitchCurve(cfg, morae, timings, totalDurationMS, finalPhraseIsQuestion(cfg.Text))
			if err != nil {
				return nil, err
			}
			result.FramePitchCurve = curve
		}
		if result.FramePitchCurve != nil && cfg.PitchCurve == nil {
			// 合成と同じく、自動輪郭へ境界音調を加える。
			result.FramePitchCurve = profile.ApplyBoundaryTone(cfg, result.FramePitchCurve, finalPhraseEndMS(morae, timings), finalPhraseIsQuestion(cfg.Text))
		}
		manualContour, manualMode, err := ResolveManualPitchCurve(cfg, reading, morae, timings, totalDurationMS)
		if err != nil {
			return nil, err
		}
		if manualContour != nil {
			result.FramePitchCurve = mergeManualPitchCurve(result.FramePitchCurve, manualContour, manualMode)
		}
	}
	if result.FramePitchCurve != nil {
		for index, mora := range morae {
			if !mora.Pause {
				result.PitchPoints[index] = pitchCurveCentsAt(result.FramePitchCurve, result.MoraPositionsMS[index])
			}
		}
	}
	return result, nil
}
