//go:build js

package classic

import (
	"errors"
	"github.com/yh2237/audiodsp/wav"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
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

func (r *Renderer) Render(_ *base.ClassicPhrase, _ base.ClassicConfig) (*wav.PCM, error) {
	return nil, errUnsupported
}

func resamplerFlags(string) ([]flags.Descriptor, string) { return nil, "" }
