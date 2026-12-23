package render

import "github.com/yh2237/UtauTTS/internal/render/base"

type (
	Renderer       = base.Renderer
	Config         = base.Config
	ClassicOptions = base.ClassicOptions
	WorldOptions   = base.WorldOptions
	EnvelopeTarget = base.EnvelopeTarget
	PitchCurve     = base.PitchCurve
	F0Track        = base.F0Track
)

const (
	RendererWorld         = base.RendererWorld
	RendererClassic       = base.RendererClassic
	WavtoolConvergence    = base.WavtoolConvergence
	WavtoolSimple         = base.WavtoolSimple
	CVVCTimingSequential  = base.CVVCTimingSequential
	MaxIntonationStrength = base.MaxIntonationStrength
	DefaultReleaseMS      = base.DefaultReleaseMS
)

func ClearWAVCache() { base.ClearWAVCache() }
