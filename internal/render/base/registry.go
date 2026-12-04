package base

import (
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/audiodsp/wav"
)

type RendererInfo struct {
	ID          string             `json:"id"`
	DisplayName string             `json:"display_name"`
	Available   bool               `json:"available"`
	Reason      string             `json:"reason,omitempty"`
	Deprecated  bool               `json:"deprecated,omitempty"`
	Flags       []flags.Descriptor `json:"flags,omitempty"`
}

type Renderer interface {
	ID() string
	Info() RendererInfo
	Render(*plan.Plan, Config) (*wav.PCM, error)
}

// FlagDescriptorProviderは設定（選択リサンプラー等）に応じて有効なフラグ定義を返す任意の拡張。
type FlagDescriptorProvider interface {
	FlagDescriptors(Config) []flags.Descriptor
}

type RenderFunc func(*plan.Plan, Config) (*wav.PCM, error)

// TestRendererを設定すると、登録済みレンダラーの代わりにこれで描画する。rendertestが設定する。
var TestRenderer RenderFunc
