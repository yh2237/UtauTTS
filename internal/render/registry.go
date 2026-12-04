package render

import (
	"fmt"
	"strings"
	"sync"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/classic"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/render/world"
)

var (
	registryMu    sync.RWMutex
	registryOrder []string
	registryMap   = map[string]base.Renderer{}
)

func init() {
	RegisterRenderer(world.Renderer{})
	RegisterRenderer(classic.Renderer{})
}

type (
	ClassicTool        = classic.Tool
	ClassicToolCatalog = classic.ToolCatalog
	FlagDescriptor     = flags.Descriptor
	FlagEntry          = flags.Entry
	FlagSet            = flags.FlagSet
	RendererInfo       = base.RendererInfo
)

func ParseFlags(raw, rendererID, resamplerID string, catalog *ClassicToolCatalog) (FlagSet, error) {
	normalized, err := flags.Normalize(raw)
	if err != nil {
		return FlagSet{}, err
	}
	if normalized == "" {
		return FlagSet{}, nil
	}
	var descriptors []flags.Descriptor
	if r, lookupErr := LookupRenderer(rendererID); lookupErr == nil {
		if provider, ok := r.(base.FlagDescriptorProvider); ok {
			cfg := base.Config{
				Renderer: rendererID,
				Classic: base.ClassicOptions{
					Resampler: resamplerID,
					Catalog:   catalog,
				},
			}
			descriptors = provider.FlagDescriptors(cfg)
		} else {
			descriptors = r.Info().Flags
		}
	}
	return flags.ParseWithDescriptors(normalized, descriptors), nil
}

func WorldFlagDescriptors() []FlagDescriptor {
	return flags.WorldDescriptors()
}

func DiscoverClassicTools(directories []string) ClassicToolCatalog {
	return classic.DiscoverTools(directories)
}

func DefaultClassicToolDirectories() []string {
	return classic.DefaultToolDirectories()
}

// RegisterRendererはレンダラーを同じ層へ登録する。同名なら上書きする。
func RegisterRenderer(r base.Renderer) {
	if r == nil {
		return
	}
	id := strings.ToLower(strings.TrimSpace(r.ID()))
	if id == "" {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := registryMap[id]; !exists {
		registryOrder = append(registryOrder, id)
	}
	registryMap[id] = r
}

// LookupRendererはIDからレンダラーを返す。空文字は既定のworldを返す。
func LookupRenderer(id string) (base.Renderer, error) {
	key := strings.ToLower(strings.TrimSpace(id))
	if key == "" {
		key = base.RendererWorld
	}
	registryMu.RLock()
	r, ok := registryMap[key]
	registryMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("unknown renderer %q", id)
	}
	return r, nil
}

// RendererIDsは登録済みレンダラーのID一覧を登録順で返す。
func RendererIDs() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return append([]string(nil), registryOrder...)
}

// RendererInfosは登録済みレンダラーのメタ情報一覧を登録順で返す。
func RendererInfos() []RendererInfo {
	registryMu.RLock()
	defer registryMu.RUnlock()
	infos := make([]RendererInfo, 0, len(registryOrder))
	for _, id := range registryOrder {
		if r, ok := registryMap[id]; ok {
			infos = append(infos, r.Info())
		}
	}
	return infos
}
