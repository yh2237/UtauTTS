package render

import (
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

type (
	Renderer       = base.Renderer
	Config         = base.Config
	ClassicOptions = base.ClassicOptions
	EnvelopeTarget = base.EnvelopeTarget
	TimingTarget   = base.TimingTarget
	TimingWarp     = worldrender.TimingWarp
	PitchCurve     = base.PitchCurve
	PitchDetail    = base.PitchDetail
	F0Track        = base.F0Track
	RenderPhrase   = base.RenderPhrase
	Result         = base.Result
	Report         = base.Report
	UnitReport     = base.UnitReport
	RenderedPlan   = base.RenderedPlan
	RenderedUnit   = base.RenderedUnit
)

type RenderDiagnostic struct {
	Severity string `json:"severity,omitempty"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message"`
}

const (
	RendererWorld                = base.RendererWorld
	RendererClassic              = base.RendererClassic
	WavtoolConvergence           = base.WavtoolConvergence
	WavtoolSimple                = base.WavtoolSimple
	CVVCTimingSequential         = base.CVVCTimingSequential
	MaxIntonationStrength        = base.MaxIntonationStrength
	DefaultReleaseMS             = base.DefaultReleaseMS
	WorldRenderModeAdaptive      = base.WorldRenderModeAdaptive
	WorldRenderModeV13Compatible = base.WorldRenderModeV13Compatible
)

func ClearWAVCache() { base.ClearWAVCache() }
