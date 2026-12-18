package synth

import (
	"context"

	"github.com/yh2237/UtauTTS/internal/lifecycle"
	"github.com/yh2237/UtauTTS/internal/plugin"
	"github.com/yh2237/UtauTTS/internal/render"
)

type RuntimeConfig struct {
	OpenJTalkPath       string
	OpenJTalkDictionary string
	WorldEnginePath     string
	ModelDirectories    []string
	ToolDirectories     []string
}

type Runtime struct {
	Catalog *plugin.Catalog
	Service *Service
	scope   *lifecycle.Scope
}

func NewRuntime(config RuntimeConfig, voicebanks VoicebankResolver) (*Runtime, error) {
	catalog := plugin.DiscoverWithDefaults(config.ModelDirectories)
	scope := lifecycle.New()
	service := NewService(catalog, config.OpenJTalkPath, config.OpenJTalkDictionary, voicebanks)
	service.worldEnginePath = config.WorldEnginePath
	service.renderers = render.NewRegistry(config.ToolDirectories)
	service.scope = scope
	return &Runtime{Catalog: catalog, Service: service, scope: scope}, nil
}

func (r *Runtime) Begin(ctx context.Context) (context.Context, func(), error) {
	return r.scope.Begin(ctx)
}

func (r *Runtime) Reload(reload func() error) error {
	return r.scope.Reset(func() error {
		if r.Service != nil {
			r.Service.RefreshTools()
		}
		if reload != nil {
			return reload()
		}
		return nil
	})
}

func (r *Runtime) Close() error {
	return r.scope.Close()
}
