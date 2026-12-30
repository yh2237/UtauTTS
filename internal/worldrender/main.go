package worldrender

import (
	"context"
	"fmt"
	"runtime"

	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
	"github.com/yh2237/audiodsp/wav"
)

type phraseInput struct {
	WorldEnginePath string       `json:"world_engine_path"`
	SampleRate      int          `json:"sample_rate"`
	F0Curve         []float64    `json:"f0_curve"`
	Units           []Unit       `json:"units"`
	Flags           []FrameFlags `json:"flags,omitempty"`
	timingWarp      *TimingWarp
	levels          []PhoneLevel
	envelope        *spectralenvelope.Target
}

func newPhraseInput(enginePath string, phrase Phrase) phraseInput {
	return phraseInput{
		WorldEnginePath: enginePath, SampleRate: phrase.SampleRate,
		F0Curve: phrase.F0Curve, Units: phrase.Units, Flags: phrase.Flags,
		timingWarp: phrase.TimingWarp,
		levels:     phrase.Levels,
		envelope:   phrase.Envelope,
	}
}

type Unit struct {
	Speech            *SpeechTiming   `json:"speech,omitempty"`
	LegacyMix         bool            `json:"legacy_mix,omitempty"`
	GapRepair         bool            `json:"gap_repair,omitempty"`
	CacheKey          string          `json:"cache_key"`
	Source            string          `json:"source"`
	FRQPath           string          `json:"frq_path"`
	PositionMS        float64         `json:"position_ms"`
	SkipMS            float64         `json:"skip_ms"`
	LengthMS          float64         `json:"length_ms"`
	FadeInMS          float64         `json:"fade_in_ms"`
	FadeOutMS         float64         `json:"fade_out_ms"`
	OffsetMS          float64         `json:"offset_ms"`
	RequiredLengthMS  float64         `json:"required_length_ms"`
	ConsonantMS       float64         `json:"consonant_ms"`
	CutoffMS          float64         `json:"cutoff_ms"`
	ConsonantVelocity float64         `json:"consonant_velocity"`
	Volume            float64         `json:"volume"`
	VolumeSet         bool            `json:"volume_set"`
	Pan               float64         `json:"pan,omitempty"`
	EnergyFactor      float64         `json:"energy_factor"`
	Envelope          []EnvelopePoint `json:"envelope"`
}

type EnvelopePoint struct {
	XMS float64 `json:"x_ms"`
	Y   float64 `json:"y"`
}

func newRendererState() *rendererState {
	return &rendererState{
		worldEngines: make(map[string]worldEngine),
		worldUnits:   newWorldFeatureCache(worldFeatureCacheEntries()),
	}
}

func worldFeatureCacheEntries() int {
	switch runtime.GOOS {
	case "android", "js":
		return 128
	}
	return 1024
}

// Rendererは読み込んだWORLDエンジンと分析結果を持ち続ける。同時には呼ばない。
type Renderer struct {
	state *rendererState
}

func NewRenderer() *Renderer {
	return &Renderer{state: newRendererState()}
}

// Renderは句をWORLDで描画する。enginePathはWORLDのライブラリ。
func (renderer *Renderer) Render(ctx context.Context, phrase Phrase, enginePath string) (*wav.PCM, []SpeechResult, error) {
	input := newPhraseInput(enginePath, phrase)
	audio, results, err := renderManifest(ctx, input, renderer.state)
	if err != nil {
		return nil, nil, err
	}
	return &wav.PCM{SampleRate: input.SampleRate, Channels: audio.channels, Data: pcm16(audio.samples)}, results, nil
}

func (renderer *Renderer) Envelopes(ctx context.Context, phrases []Phrase, enginePath string) ([]spectralenvelope.Track, error) {
	engine, err := renderer.state.engine(enginePath)
	if err != nil {
		return nil, err
	}
	inputs := make([]phraseInput, len(phrases))
	for i, phrase := range phrases {
		inputs[i] = newPhraseInput(enginePath, phrase)
	}
	return measureWorldEnvelopes(ctx, engine, inputs)
}

type rendererState struct {
	worldEngines map[string]worldEngine
	worldUnits   *worldFeatureCache
}

func (state *rendererState) engine(path string) (worldEngine, error) {
	if engine := state.worldEngines[path]; engine != nil {
		return engine, nil
	}
	engine, err := openWorldEngine(path)
	if err != nil {
		return nil, err
	}
	for path, previous := range state.worldEngines {
		_ = previous.Close()
		delete(state.worldEngines, path)
	}
	state.worldEngines[path] = engine
	return engine, nil
}

func renderManifest(ctx context.Context, input phraseInput, state *rendererState) (worldAudio, []SpeechResult, error) {
	if len(input.Units) == 0 {
		return worldAudio{}, nil, fmt.Errorf("manifest has no synthesis data")
	}
	if state == nil {
		engine, err := openWorldEngine(input.WorldEnginePath)
		if err != nil {
			return worldAudio{}, nil, err
		}
		defer engine.Close()
		return renderUtauTTSWorldPhrase(ctx, engine, input, nil)
	}
	engine, err := state.engine(input.WorldEnginePath)
	if err != nil {
		return worldAudio{}, nil, err
	}
	return renderUtauTTSWorldPhrase(ctx, engine, input, state.worldUnits)
}
