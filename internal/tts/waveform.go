package tts

import (
	"fmt"
	"slices"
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

type waveformPlan struct {
	plan         *plan.Plan
	profile      languageProfile
	prosody      *prosody.Model
	features     []prosody.FeatureFrame
	predictions  []prosody.Prediction
	stretchAdapt bool
}

func planWaveform(cfg Config, utterance linguistics.Utterance) (waveformPlan, error) {
	result, err := predictWaveform(cfg, utterance)
	if err != nil {
		return result, err
	}
	err = result.selectUnits(cfg, utterance, settings.NormalizeRenderer(cfg.Renderer) == render.RendererClassic)
	return result, err
}

func predictWaveform(cfg Config, utterance linguistics.Utterance) (waveformPlan, error) {
	start := time.Now()
	result := waveformPlan{profile: languageProfileFor(utterance.Language, utterance.Phonemizer)}
	var err error
	if result.prosody, err = resolveProsodyModelForProfile(cfg, result.profile); err != nil {
		return result, fmt.Errorf("load prosody model: %w", err)
	}
	traceMark(&start, "prosodyModel")
	result.features, result.predictions, err = resolveProsodyComputation(cfg, result.profile, result.prosody, utterance.Morae, utterance.Reading)
	traceMark(&start, "prosody")
	return result, err
}

func (p *waveformPlan) selectUnits(cfg Config, utterance linguistics.Utterance, metadataOnly bool) error {
	start := time.Now()
	ph, err := phonemizer.Resolve(utterance.Phonemizer)
	if err != nil {
		return fmt.Errorf("language %q: %w", utterance.Language, err)
	}
	aliases, err := ph.Aliases(utterance, cfg.Voicebank.AliasConfig(cfg.Tone, cfg.Color))
	if err != nil {
		return fmt.Errorf("phonemize aliases: %w", err)
	}
	traceMark(&start, "phonemize")
	selections, err := cfg.Voicebank.ResolveWithConfig(utterance.Morae, voicebank.ResolveConfig{
		MetadataOnly: metadataOnly, Tone: cfg.Tone, Color: cfg.Color, AliasPolicy: cfg.AliasPolicy, Aliases: aliases,
	})
	if err != nil {
		return fmt.Errorf("resolve voicebank units: %w", err)
	}
	traceMark(&start, "select")
	p.plan, p.stretchAdapt, err = buildSynthesisPlan(cfg, p.profile, utterance, selections, p.predictions, metadataOnly)
	traceMark(&start, "plan")
	return err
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

func synthesizeUtterance(cfg Config, utterance linguistics.Utterance) (*Result, error) {
	planned, err := planWaveform(cfg, utterance)
	if err != nil {
		return nil, err
	}
	synthesisPlan, profile := planned.plan, planned.profile
	start := time.Now()
	pitch, err := resolveSynthesisPitch(cfg, planned, utterance)
	if err != nil {
		return nil, err
	}
	applyPredictedEnergy(cfg, planned, utterance)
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
	rendered, err := render.Render(synthesisPlan, render.Config{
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
	durations, positions := moraLayout(moraTimings(utterance.Morae, synthesisPlan))
	return &Result{
		Voicebank:           cfg.Voicebank,
		Plan:                synthesisPlan,
		Audio:               rendered.Audio,
		RenderReport:        &rendered.Report,
		MoraDurationsMS:     durations,
		MoraPositionsMS:     positions,
		PitchPoints:         pitchPoints(utterance.Morae, positions, pitch.Automatic),
		ProsodyModelApplied: waveformProsodyModelApplied(cfg, profile, planned.prosody),
	}, nil
}

func moraLayout(timings []prosody.MoraTiming) (durations, positions []float64) {
	durations, positions = make([]float64, len(timings)), make([]float64, len(timings))
	for index, timing := range timings {
		durations[index], positions[index] = timing.DurationMS, timing.StartMS+timing.DurationMS/2
	}
	return durations, positions
}

func pitchPoints(morae []linguistics.Mora, positions []float64, curve *render.PitchCurve) []float64 {
	points := make([]float64, len(morae))
	for index, mora := range morae {
		if curve != nil && !mora.Pause {
			points[index] = pitchCurveCentsAt(curve, positions[index])
		}
	}
	return points
}

func predictUtteranceProsody(cfg Config, utterance linguistics.Utterance) (*ProsodyPreview, error) {
	cfg.Phonemizer = utterance.Phonemizer
	planned, err := predictWaveform(cfg, utterance)
	if err != nil {
		return nil, err
	}
	planned.plan = plan.Outline(utterance.Morae, planConfig(cfg, planned.profile, planned.predictions))
	durations, positions := moraLayout(planned.plan.MoraTimings)
	result := &ProsodyPreview{
		Reading: utterance.Reading, Morae: append([]linguistics.Mora(nil), utterance.Morae...),
		Features:            append([]prosody.FeatureFrame(nil), planned.features...),
		MoraDurationsMS:     durations,
		MoraPositionsMS:     positions,
		ProsodyModelApplied: waveformProsodyModelApplied(cfg, planned.profile, planned.prosody),
	}
	if applyPitchEnabled(cfg) {
		if unifiedF0Head(planned.prosody) != nil && cfg.PitchCurve == nil && cfg.Voicebank != nil {
			placed, config := planned, cfg
			config.Phonemizer = utterance.Phonemizer
			if applyAliasProfile(cfg.Voicebank, &config) == nil && placed.selectUnits(config, utterance, true) == nil {
				planned = placed
			}
		}
		pitch, err := resolveSynthesisPitch(cfg, planned, utterance)
		if err != nil {
			return nil, err
		}
		if pitch.Curve != nil {
			result.FramePitchCurve = &render.PitchCurve{FrameMS: pitch.Curve.FrameMS, Cents: slices.Clone(pitch.Curve.Cents)}
		}
	}
	result.PitchPoints = pitchPoints(result.Morae, positions, result.FramePitchCurve)
	return result, nil
}
