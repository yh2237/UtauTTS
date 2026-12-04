package classic

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
)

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

func builtInWavtools() []Tool {
	return []Tool{
		{ID: base.WavtoolConvergence, DisplayName: base.WavtoolConvergence, BuiltIn: true},
		{ID: base.WavtoolSimple, DisplayName: base.WavtoolSimple, BuiltIn: true},
	}
}

func catalogFromOptions(opts base.ClassicOptions) *ToolCatalog {
	if opts.Catalog == nil {
		return nil
	}
	if cat, ok := opts.Catalog.(*ToolCatalog); ok && cat != nil {
		return cat
	}
	if cat, ok := opts.Catalog.(ToolCatalog); ok {
		return &cat
	}
	return nil
}

// ResolveResamplerToolはID・ベース名または明示パスからリサンプラーTool（パスとフラグ定義）を解決する。
func ResolveResamplerTool(name, explicitPath string, directories []string, cached *ToolCatalog) (Tool, error) {
	if explicit := strings.TrimSpace(explicitPath); explicit != "" {
		if err := ensureExecutableFile(explicit); err != nil {
			return Tool{}, fmt.Errorf("external resampler %q: %w", explicit, err)
		}
		if cached != nil {
			for _, t := range cached.Resamplers {
				if strings.EqualFold(t.Path, explicit) {
					return t, nil
				}
			}
		}
		return Tool{ID: filepath.Base(explicit), DisplayName: filepath.Base(explicit), Path: explicit}, nil
	}
	query := strings.TrimSpace(name)
	if query == "" {
		return Tool{}, fmt.Errorf("classic renderer requires a resampler")
	}
	catalog := cached
	if catalog == nil {
		discovered := DiscoverTools(directories)
		catalog = &discovered
	}
	return matchTool(catalog.Resamplers, query, "resampler")
}

// ResolveResamplerはID・ベース名または明示パスからリサンプラー実行ファイルを解決する。
func ResolveResampler(name, explicitPath string, directories []string) (string, error) {
	return ResolveResamplerWithCatalog(name, explicitPath, directories, nil)
}

// ResolveResamplerWithCatalogは探索済みカタログがあれば再走査せずリサンプラーを解決する。
func ResolveResamplerWithCatalog(name, explicitPath string, directories []string, cached *ToolCatalog) (string, error) {
	tool, err := ResolveResamplerTool(name, explicitPath, directories, cached)
	if err != nil {
		return "", err
	}
	return tool.Path, nil
}

// ResolveWavtoolはID・ベース名または明示パスからWavtool種別（convergence / simple / external）とパスを解決する。
func ResolveWavtool(name, explicitPath string, directories []string) (kind string, path string, err error) {
	return ResolveWavtoolWithCatalog(name, explicitPath, directories, nil)
}

// ResolveWavtoolWithCatalogは探索済みカタログがあれば再走査せずWavtoolを解決する。
func ResolveWavtoolWithCatalog(name, explicitPath string, directories []string, cached *ToolCatalog) (kind string, path string, err error) {
	if explicit := strings.TrimSpace(explicitPath); explicit != "" {
		if statErr := ensureExecutableFile(explicit); statErr != nil {
			return "", "", fmt.Errorf("external wavtool %q: %w", explicit, statErr)
		}
		return "external", explicit, nil
	}
	query := strings.TrimSpace(name)
	if query == "" || strings.EqualFold(query, base.WavtoolConvergence) {
		return base.WavtoolConvergence, "", nil
	}
	if strings.EqualFold(query, base.WavtoolSimple) {
		return base.WavtoolSimple, "", nil
	}
	catalog := cached
	if catalog == nil {
		discovered := DiscoverTools(directories)
		catalog = &discovered
	}
	tool, matchErr := matchTool(catalog.Wavtools, query, "wavtool")
	if matchErr != nil {
		return "", "", matchErr
	}
	if tool.BuiltIn {
		return tool.ID, "", nil
	}
	return "external", tool.Path, nil
}

func matchTool(tools []Tool, query, kind string) (Tool, error) {
	normalized := filepath.ToSlash(strings.TrimSpace(query))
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
		return Tool{}, fmt.Errorf("ambiguous %s %q; specify its relative path", kind, query)
	}
	return Tool{}, fmt.Errorf("unknown %s %q", kind, query)
}

func ensureExecutableFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("path is a directory")
	}
	return nil
}
