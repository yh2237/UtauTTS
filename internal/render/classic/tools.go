package classic

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
)

type (
	Tool        = base.Tool
	ToolCatalog = base.ToolCatalog
)

// Rendererはresamplers/・wavtools/のツールで描画する。ツールは初めて使うときに探し、RefreshToolsまで覚えておく。
type Renderer struct {
	directories []string
	mu          sync.Mutex
	catalog     *ToolCatalog
}

var _ base.ClassicRenderer = (*Renderer)(nil)

// Newはdirectories配下のresamplers/・wavtools/を探すレンダラーを作る。空なら既定の場所を探す。
func New(directories []string) *Renderer {
	return &Renderer{directories: append([]string(nil), directories...)}
}

func (r *Renderer) ID() string { return base.RendererClassic }

func (r *Renderer) Tools() ToolCatalog {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.catalog == nil {
		discovered := DiscoverTools(r.directories)
		r.catalog = &discovered
	}
	return *r.catalog
}

func (r *Renderer) RefreshTools() {
	r.mu.Lock()
	r.catalog = nil
	r.mu.Unlock()
}

func (r *Renderer) FlagDescriptors(cfg base.ClassicConfig) []flags.Descriptor {
	tool, err := r.resampler(cfg)
	if err != nil {
		return nil
	}
	return tool.Flags
}

// resamplerは空のIDに最初のリサンプラーを使う。
func (r *Renderer) resampler(cfg base.ClassicConfig) (Tool, error) {
	if explicit := strings.TrimSpace(cfg.Classic.ResamplerPath); explicit != "" {
		path, err := explicitToolPath(explicit)
		if err != nil {
			return Tool{}, fmt.Errorf("external resampler %q: %w", explicit, err)
		}
		descriptors, source := resamplerFlags(path)
		name := filepath.Base(path)
		return Tool{ID: name, DisplayName: name, Path: path, Flags: descriptors, FlagsSource: source}, nil
	}
	resamplers := r.Tools().Resamplers
	query := strings.TrimSpace(cfg.Resampler)
	if query == "" {
		if len(resamplers) == 0 {
			return Tool{}, errors.New("no resampler found in resamplers/")
		}
		return resamplers[0], nil
	}
	return matchTool(resamplers, query, "resampler")
}

// wavtoolはkindにconvergence・simple・externalのどれかを返す。空のIDはconvergence。
func (r *Renderer) wavtool(cfg base.ClassicConfig) (kind string, path string, err error) {
	if explicit := strings.TrimSpace(cfg.Classic.WavtoolPath); explicit != "" {
		path, err := explicitToolPath(explicit)
		if err != nil {
			return "", "", fmt.Errorf("external wavtool %q: %w", explicit, err)
		}
		return "external", path, nil
	}
	query := strings.TrimSpace(cfg.Wavtool)
	if query == "" {
		return base.WavtoolConvergence, "", nil
	}
	tool, err := matchTool(r.Tools().Wavtools, query, "wavtool")
	if err != nil {
		return "", "", err
	}
	if tool.BuiltIn {
		return tool.ID, "", nil
	}
	return "external", tool.Path, nil
}

func builtInWavtools() []Tool {
	return []Tool{
		{ID: base.WavtoolConvergence, DisplayName: base.WavtoolConvergence, BuiltIn: true},
		{ID: base.WavtoolSimple, DisplayName: base.WavtoolSimple, BuiltIn: true},
	}
}

func matchTool(tools []Tool, query, kind string) (Tool, error) {
	normalized := strings.ReplaceAll(strings.TrimSpace(query), "\\", "/")
	for _, tool := range tools {
		if tool.ID == normalized {
			return tool, nil
		}
	}
	// サブフォルダを省略したファイル名や拡張子なしの名前でも、1つに決まれば使う。
	var matches []Tool
	for _, tool := range tools {
		baseName := filepath.Base(tool.ID)
		stem := strings.TrimSuffix(baseName, filepath.Ext(baseName))
		if strings.EqualFold(tool.ID, normalized) || strings.EqualFold(baseName, normalized) || strings.EqualFold(stem, normalized) {
			matches = append(matches, tool)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		ids := make([]string, len(matches))
		for i, tool := range matches {
			ids[i] = tool.ID
		}
		return Tool{}, fmt.Errorf("ambiguous %s %q; specify a relative path: %s", kind, query, strings.Join(ids, ", "))
	}
	return Tool{}, fmt.Errorf("unknown %s %q", kind, query)
}

// CLIの相対パスは、ツールを起動するフォルダではなく今のフォルダから読む。
func explicitToolPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("path is a directory")
	}
	return abs, nil
}
