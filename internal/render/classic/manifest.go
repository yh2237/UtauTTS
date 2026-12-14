//go:build !js

package classic

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/render/flags"
	"gopkg.in/yaml.v3"
)

type openUtauExpression struct {
	SkipOutputIfDefault bool     `yaml:"skip_output_if_default"`
	Name                string   `yaml:"name"`
	Abbr                string   `yaml:"abbr"`
	Type                string   `yaml:"type"`
	Min                 float64  `yaml:"min"`
	Max                 float64  `yaml:"max"`
	DefaultValue        float64  `yaml:"default_value"`
	IsFlag              bool     `yaml:"is_flag"`
	Flag                string   `yaml:"flag"`
	Options             []string `yaml:"options"`
}

func discoverResamplerFlags(executablePath string) ([]flags.Descriptor, string) {
	var result []flags.Descriptor
	source := ""

	manifest := loadOpenUtauManifest(executablePath)
	if loaded := manifest.descriptors(); len(loaded) > 0 || manifest.ExpressionFilter {
		result = loaded
		source = "manifest"
	} else if profile, ok := builtinProfile(executablePath); ok {
		result = profile
		source = "profile"
	} else {
		result = fallbackDescriptors()
		source = "fallback"
	}

	if !manifest.ExpressionFilter && strings.Contains(strings.ToLower(filepath.Base(executablePath)), "moresampler") {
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

type resamplerManifest struct {
	Expressions      yaml.Node `yaml:"expressions"`
	ExpressionFilter bool      `yaml:"expression_filter"`
	Files            []string  `yaml:"files"`
}

func loadOpenUtauManifest(path string) resamplerManifest {
	stem := strings.TrimSuffix(path, filepath.Ext(path))
	for _, ext := range []string{".yaml", ".yml"} {
		data, err := os.ReadFile(stem + ext)
		if err != nil {
			continue
		}
		var doc yaml.Node
		if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
			break
		}
		root := doc.Content[0]
		for i := 0; i < len(root.Content); i += 2 {
			root.Content[i].Value = strings.ToLower(root.Content[i].Value)
		}
		var m resamplerManifest
		if root.Decode(&m) == nil {
			return m
		}
		break
	}
	return resamplerManifest{}
}

func (m resamplerManifest) descriptors() []flags.Descriptor {
	exprNode := m.Expressions
	if exprNode.Kind != yaml.MappingNode {
		return nil
	}
	seenAbbr := map[string]bool{}
	var descriptors []flags.Descriptor
	seen := map[string]bool{}
	for i := 0; i+1 < len(exprNode.Content); i += 2 {
		key := strings.ToLower(strings.TrimSpace(exprNode.Content[i].Value))
		if seenAbbr[key] {
			continue
		}
		seenAbbr[key] = true
		var exp openUtauExpression
		if err := exprNode.Content[i+1].Decode(&exp); err != nil {
			continue
		}
		flagKey := strings.TrimSpace(exp.Flag)
		options := strings.EqualFold(exp.Type, "options") || len(exp.Options) > 0
		if strings.EqualFold(exp.Type, "curve") || (options && !exp.IsFlag) || (!options && flagKey == "") {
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
		if options {
			kind = "options"
		} else if exp.Type == "" && exp.Min == 0 && exp.Max == 0 {
			kind = "toggle"
		}
		descriptors = append(descriptors, flags.Descriptor{
			Flag:                flagKey,
			SkipOutputIfDefault: exp.SkipOutputIfDefault && kind == "numerical",
			Name:                name,
			Abbr:                abbr,
			Type:                kind,
			Min:                 exp.Min,
			Max:                 exp.Max,
			Default:             exp.DefaultValue,
			Options:             append([]string(nil), exp.Options...),
			Source:              "manifest",
		})
	}
	return descriptors
}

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

func (m resamplerManifest) filterFlags(raw string, descriptors []flags.Descriptor) string {
	if raw == "" || (!m.ExpressionFilter && !slices.ContainsFunc(descriptors, func(d flags.Descriptor) bool { return d.SkipOutputIfDefault })) {
		return raw
	}
	parsed := flags.ParseWithDescriptors(raw, descriptors)
	var result strings.Builder
	for _, entry := range parsed.Entries {
		emit := !m.ExpressionFilter
		for _, d := range descriptors {
			if d.Type == "options" {
				if !slices.Contains(d.Options, entry.String()) {
					continue
				}
			} else if !slices.Contains(d.Keys(), entry.Key) {
				continue
			}
			emit = !(d.SkipOutputIfDefault && entry.HasValue && entry.Value == int(d.Default))
			break
		}
		if emit {
			result.WriteString(entry.String())
		}
	}
	return result.String()
}
