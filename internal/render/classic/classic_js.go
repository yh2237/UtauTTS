//go:build js

package classic

import (
	"errors"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/audiodsp/wav"
)

// RendererはWeb/WASM環境では外部プロセスを起動できないため未対応エラーを返す。
type Renderer struct{}

func (Renderer) ID() string { return base.RendererClassic }

func (Renderer) Info() base.RendererInfo {
	return base.RendererInfo{
		ID:          base.RendererClassic,
		DisplayName: "Classic",
		Available:   false,
		Reason:      "classic renderer is not supported on web/wasm",
		Deprecated:  true,
	}
}

func (Renderer) Render(_ *plan.Plan, _ base.Config) (*wav.PCM, error) {
	return nil, errors.New("classic renderer is not supported on web/wasm")
}
