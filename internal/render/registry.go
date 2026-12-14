package render

import (
	"sync"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/classic"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/render/world"
)

type (
	Registry       = base.Registry
	RendererInfo   = base.RendererInfo
	RenderSettings = base.RenderSettings
	ToolError      = base.ToolError
	Tool           = base.Tool
	ToolCatalog    = base.ToolCatalog
	FlagDescriptor = flags.Descriptor
	FlagEntry      = flags.Entry
	FlagSet        = flags.FlagSet
)

func NewRegistry(toolDirectories []string) *Registry {
	return base.NewRegistry(world.Renderer{}, classic.New(toolDirectories))
}

var (
	defaultRegistryOnce sync.Once
	defaultRegistry     *Registry
)

// DefaultRegistryはConfig.Renderersがないときに使う。ツールは既定の場所から探す。
func DefaultRegistry() *Registry {
	defaultRegistryOnce.Do(func() { defaultRegistry = NewRegistry(nil) })
	return defaultRegistry
}

func FlagDescriptors(cfg Config) []flags.Descriptor {
	renderer, err := registryOf(cfg).Lookup(cfg.Renderer)
	if err != nil {
		return nil
	}
	return base.RendererFlags(renderer, cfg)
}

// ParseFlagsはレンダラーとリサンプラーのフラグ名で文字列を区切る。
func ParseFlags(raw string, settings RenderSettings, registry *Registry) (FlagSet, error) {
	normalized, err := flags.Normalize(raw)
	if err != nil {
		return FlagSet{}, err
	}
	if normalized == "" {
		return FlagSet{}, nil
	}
	descriptors := FlagDescriptors(Config{RenderSettings: settings, Renderers: registry})
	return flags.ParseWithDescriptors(normalized, descriptors), nil
}

func registryOf(cfg Config) *Registry {
	if cfg.Renderers != nil {
		return cfg.Renderers
	}
	return DefaultRegistry()
}
