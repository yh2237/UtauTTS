//go:build !js

package classic

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/render/flags"
	"gopkg.in/yaml.v3"
)

type openUtauExpression struct {
	Name         string   `yaml:"name"`
	Abbr         string   `yaml:"abbr"`
	Type         string   `yaml:"type"`
	Min          float64  `yaml:"min"`
	Max          float64  `yaml:"max"`
	DefaultValue float64  `yaml:"default_value"`
	IsFlag       bool     `yaml:"is_flag"`
	Flag         string   `yaml:"flag"`
	Options      []string `yaml:"options"`
}

// discoverResamplerFlagsは次の3段でリサンプラーのフラグ一覧を自動認識する：
// 1. 実行ファイルと同名・同フォルダの OpenUtau 互換 .yaml（.yml）
// 2. 定番リサンプラーの内蔵プロファイル（ファイル名判別）
// 3. 未知リサンプラー向けの基本フォールバック
// moresamplerでは同フォルダのmoreconfig.txtにあるmeta-flag-Nも追加する。
func discoverResamplerFlags(executablePath string) ([]flags.Descriptor, string) {
	var result []flags.Descriptor
	source := ""

	if loaded, ok := loadOpenUtauManifest(executablePath); ok {
		result = loaded
		source = "manifest"
	} else if profile, ok := builtinProfile(executablePath); ok {
		result = profile
		source = "profile"
	} else {
		result = fallbackDescriptors()
		source = "fallback"
	}

	if strings.Contains(strings.ToLower(filepath.Base(executablePath)), "moresampler") {
		if meta := loadMoreconfigMetaFlags(filepath.Join(filepath.Dir(executablePath), "moreconfig.txt")); len(meta) > 0 {
			seen := make(map[string]bool, len(result))
			for _, d := range result {
				seen[d.Flag] = true
			}
			for _, m := range meta {
				if !seen[m.Flag] {
					result = append(result, m)
					seen[m.Flag] = true
				}
			}
		}
	}
	return result, source
}

// loadOpenUtauManifestは実行ファイルの横にある<basename>.yaml（または.yml）を読む。
// OpenUtauのExeResampler.LoadManifest（Path.ChangeExtension(FilePath, ".yaml")）と同じ配置規則。
func loadOpenUtauManifest(executablePath string) ([]flags.Descriptor, bool) {
	stem := strings.TrimSuffix(executablePath, filepath.Ext(executablePath))
	candidates := []string{stem + ".yaml", stem + ".yml"}
	var data []byte
	for _, candidate := range candidates {
		raw, err := os.ReadFile(candidate)
		if err == nil {
			data = raw
			break
		}
	}
	if len(data) == 0 {
		return nil, false
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 {
		return nil, false
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, false
	}
	var exprNode *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if strings.EqualFold(root.Content[i].Value, "expressions") {
			exprNode = root.Content[i+1]
			break
		}
	}
	if exprNode == nil || exprNode.Kind != yaml.MappingNode {
		return nil, false
	}

	var descriptors []flags.Descriptor
	seen := map[string]bool{}
	for i := 0; i+1 < len(exprNode.Content); i += 2 {
		key := strings.TrimSpace(exprNode.Content[i].Value)
		var exp openUtauExpression
		if err := exprNode.Content[i+1].Decode(&exp); err != nil {
			continue
		}
		flagKey := strings.TrimSpace(exp.Flag)
		if !exp.IsFlag && flagKey == "" {
			continue
		}
		// OpenUtauは選択肢の式で選んだ文字列そのものをフラグにする。名前は選択肢から取る。
		for _, option := range exp.Options {
			if flagKey != "" {
				break
			}
			flagKey = flags.OptionKey(option)
		}
		if flagKey == "" {
			flagKey = strings.TrimSpace(exp.Abbr)
		}
		if flagKey == "" {
			flagKey = key
		}
		if flagKey == "" || seen[flagKey] {
			continue
		}
		seen[flagKey] = true

		name := strings.TrimSpace(exp.Name)
		if name == "" {
			name = flagKey
		}
		abbr := strings.TrimSpace(exp.Abbr)
		if abbr == "" {
			abbr = key
		}
		kind := "numerical"
		if strings.EqualFold(exp.Type, "options") || len(exp.Options) > 0 {
			kind = "options"
		} else if exp.Min == 0 && exp.Max == 0 {
			kind = "toggle"
		}
		descriptors = append(descriptors, flags.Descriptor{
			Flag:    flagKey,
			Name:    name,
			Abbr:    abbr,
			Type:    kind,
			Min:     exp.Min,
			Max:     exp.Max,
			Default: exp.DefaultValue,
			Options: append([]string(nil), exp.Options...),
			Source:  "manifest",
		})
	}
	return descriptors, len(descriptors) > 0
}

// loadMoreconfigMetaFlagsはmoreconfig.txtの「meta-flag-N ...」定義を読み取る。
func loadMoreconfigMetaFlags(path string) []flags.Descriptor {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	var result []flags.Descriptor
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		num, ok := strings.CutPrefix(key, "meta-flag-")
		if !ok || num == "" {
			continue
		}
		flagName := "M" + num
		value := strings.Join(fields[1:], " ")
		result = append(result, flags.Descriptor{
			Flag:   flagName,
			Name:   "Meta Flag " + flagName + " (" + value + ")",
			Abbr:   strings.ToLower(flagName),
			Group:  "meta",
			Type:   "toggle",
			Source: "moreconfig",
		})
	}
	return result
}
