//go:build js

package classic

import (
	"errors"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/audiodsp/wav"
)

var errUnsupported = errors.New("classic renderer is not supported on web/wasm")

func (r *Renderer) Info() base.RendererInfo {
	return base.RendererInfo{
		ID:          base.RendererClassic,
		DisplayName: "Classic",
		Available:   false,
		Reason:      errUnsupported.Error(),
		Deprecated:  true,
		UsesTools:   true,
	}
}

func (r *Renderer) Render(_ *plan.Plan, _ base.Config) (*wav.PCM, error) {
	return nil, errUnsupported
}

func resamplerFlags(string) ([]flags.Descriptor, string) { return nil, "" }
