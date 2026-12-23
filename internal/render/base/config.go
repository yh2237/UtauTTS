package base

import (
	"context"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

const (
	RendererWorld   = "world"
	RendererClassic = "classic"

	WavtoolConvergence = "convergence"
	WavtoolSimple      = "simple"
)

// RenderSettingsは発話を描くレンダラーとツール、フラグ。空はそれぞれ既定。
type RenderSettings struct {
	Renderer  string `json:"renderer,omitempty"`
	Resampler string `json:"resampler,omitempty"`
	Wavtool   string `json:"wavtool,omitempty"`
	Flags     string `json:"flags,omitempty"`
}

type ClassicConfig struct {
	Context            context.Context
	Resampler, Wavtool string
	Classic            ClassicOptions
}

type WorldConfig struct {
	Context         context.Context
	WorldEnginePath string
}

func (cfg Config) classicConfig() ClassicConfig {
	return ClassicConfig{Context: cfg.Context, Resampler: cfg.Resampler, Wavtool: cfg.Wavtool, Classic: cfg.Classic}
}

func (cfg Config) worldConfig() WorldConfig {
	return WorldConfig{Context: cfg.Context, WorldEnginePath: cfg.WorldEnginePath}
}

type Config struct {
	RenderSettings
	// Renderersがnilなら既定のレジストリを使う。
	Renderers             *Registry
	Classic               ClassicOptions
	TargetF0              *F0Track
	PitchBase             *F0Track
	Context               context.Context
	WorldEnginePath       string
	ReleaseMS             float64
	ReleaseSet            bool
	LeadingPreutteranceMS float64
	IntonationStrength    float64
	ApplyPitch            bool
	LevelSourcePitch      bool
	PitchCurve            *PitchCurve
	// PitchDetailsはApplyPitchのときだけ使う。
	PitchDetails []PitchDetail
	StretchAdapt bool
	// StretchAdaptStrengthは伸縮補正の強度。0は既定1.0、負値は恒等。
	StretchAdaptStrength float64
	EnvelopeTarget       EnvelopeTarget
	TimingTarget         TimingTarget
}

type ClassicOptions struct {
	// ResamplerPathとWavtoolPathはCLIで直接指定したツール。HTTP APIからは渡さない。
	ResamplerPath string
	WavtoolPath   string
}

// TimingTargetは文頭の余白を入れた計画と出力のフレーム数から、時間伸縮の目標を作る。
type TimingTarget func(p *plan.Plan, frames int) *worldrender.TimingWarp

const CVVCTimingSequential = plan.CVVCTimingSequential

const MaxIntonationStrength = 4.0

// DefaultReleaseMSは未指定時のリリース長。明示的な0にはReleaseSetを使う。
const DefaultReleaseMS = 20.0
