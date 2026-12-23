package base

import (
	"fmt"
	"strings"
	"sync"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
	"github.com/yh2237/audiodsp/wav"
)

type RendererInfo struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Available   bool   `json:"available"`
	Reason      string `json:"reason,omitempty"`
	Deprecated  bool   `json:"deprecated,omitempty"`
	// UsesToolsはリサンプラーとWavtoolで描画すること。フラグの定義もリサンプラーごとに決まる。
	UsesTools bool               `json:"uses_tools,omitempty"`
	Flags     []flags.Descriptor `json:"flags,omitempty"`
}

type Renderer interface {
	ID() string
	Info() RendererInfo
}

type ClassicRenderer interface {
	Renderer
	FlagDescriptors(ClassicConfig) []flags.Descriptor
	Render(*ClassicPhrase, ClassicConfig) (*wav.PCM, error)
}

type WorldRenderer interface {
	Renderer
	FlagDescriptors() []flags.Descriptor
	Render(*WorldPhrase, WorldConfig) (*WorldOutput, error)
	Envelope(*WorldPhrase, WorldConfig) (spectralenvelope.Track, error)
}

func RendererFlags(renderer Renderer, cfg Config) []flags.Descriptor {
	switch v := renderer.(type) {
	case ClassicRenderer:
		return v.FlagDescriptors(cfg.classicConfig())
	case WorldRenderer:
		return v.FlagDescriptors()
	default:
		return nil
	}
}

type ToolError struct {
	Kind string
	ID   string
	Err  error
}

func (e *ToolError) Error() string {
	if e.ID == "" {
		return e.Err.Error()
	}
	return fmt.Sprintf("%s %q: %v", e.Kind, e.ID, e.Err)
}
func (e *ToolError) Unwrap() error { return e.Err }

type Tool struct {
	ID          string             `json:"id"`
	DisplayName string             `json:"display_name"`
	Path        string             `json:"path,omitempty"`
	BuiltIn     bool               `json:"built_in,omitempty"`
	Flags       []flags.Descriptor `json:"flags,omitempty"`
	FlagsSource string             `json:"flags_source,omitempty"`
}

type ToolCatalog struct {
	Resamplers []Tool `json:"resamplers"`
	Wavtools   []Tool `json:"wavtools"`
}

// ToolProviderはresamplers/・wavtools/のツールを探すレンダラー。
type ToolProvider interface {
	Tools() ToolCatalog
	RefreshTools()
}

type Registry struct {
	mu    sync.RWMutex
	order []string
	byID  map[string]Renderer
}

func NewRegistry(renderers ...Renderer) *Registry {
	registry := &Registry{byID: map[string]Renderer{}}
	for _, r := range renderers {
		registry.Register(r)
	}
	return registry
}

// Registerは同じIDのレンダラーを置き換える。
func (r *Registry) Register(renderer Renderer) {
	if renderer == nil {
		return
	}
	id := strings.ToLower(strings.TrimSpace(renderer.ID()))
	if id == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byID[id]; !exists {
		r.order = append(r.order, id)
	}
	r.byID[id] = renderer
}

// Lookupは空のIDにworldを返す。
func (r *Registry) Lookup(id string) (Renderer, error) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		key = RendererWorld
	}
	r.mu.RLock()
	renderer, ok := r.byID[key]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown renderer %q", id)
	}
	return renderer, nil
}

func (r *Registry) Infos() []RendererInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	infos := make([]RendererInfo, 0, len(r.order))
	for _, id := range r.order {
		infos = append(infos, r.byID[id].Info())
	}
	return infos
}

func (r *Registry) Tools() ToolCatalog {
	var catalog ToolCatalog
	for _, provider := range r.toolProviders() {
		tools := provider.Tools()
		catalog.Resamplers = append(catalog.Resamplers, tools.Resamplers...)
		catalog.Wavtools = append(catalog.Wavtools, tools.Wavtools...)
	}
	return catalog
}

func (r *Registry) RefreshTools() {
	for _, provider := range r.toolProviders() {
		provider.RefreshTools()
	}
}

func (r *Registry) toolProviders() []ToolProvider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var providers []ToolProvider
	for _, id := range r.order {
		if provider, ok := r.byID[id].(ToolProvider); ok {
			providers = append(providers, provider)
		}
	}
	return providers
}

type RenderFunc func(*plan.Plan, Config) (*wav.PCM, error)

// TestRendererを設定すると、登録済みレンダラーの代わりにこれで描画する。rendertestが設定する。
var TestRenderer RenderFunc
