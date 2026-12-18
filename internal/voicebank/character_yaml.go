package voicebank

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/midi"
	"gopkg.in/yaml.v3"
)

type ToneRange struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

type Subbank struct {
	ID         string
	Color      string
	Prefix     string
	Suffix     string
	ToneRanges []ToneRange
	Source     string
	Order      int
	Tone       string
}

type SubbankOption struct {
	ID         string      `json:"id"`
	Color      string      `json:"color"`
	Prefix     string      `json:"prefix,omitempty"`
	Suffix     string      `json:"suffix,omitempty"`
	ToneRanges []ToneRange `json:"tone_ranges,omitempty"`
}

func (b *Bank) SubbankOptions() []SubbankOption {
	if b == nil || len(b.Subbanks) == 0 {
		return nil
	}
	options := make([]SubbankOption, 0, len(b.Subbanks))
	for index, subbank := range b.Subbanks {
		id := strings.TrimSpace(subbank.ID)
		if id == "" {
			id = fmt.Sprintf("subbank-%d", index)
		}
		ranges := append([]ToneRange(nil), subbank.ToneRanges...)
		options = append(options, SubbankOption{
			ID:         id,
			Color:      subbank.Color,
			Prefix:     subbank.Prefix,
			Suffix:     subbank.Suffix,
			ToneRanges: ranges,
		})
	}
	return options
}

type characterYAMLData struct {
	Name               string
	Image              string
	Portrait           string
	Subbanks           []Subbank
	DefaultPhonemizer  string
	UseFilenameAsAlias bool
}

type characterYAMLLineDiagnostic struct {
	Line    int
	Message string
}

func readCharacterYAML(root string, rootEntries ...[]os.DirEntry) (characterYAMLData, string, []Diagnostic) {
	path := findRootFile(root, "character.yaml", rootEntries...)
	if path == "" {
		path = findRootFile(root, "character.yml", rootEntries...)
	}
	if path == "" {
		return characterYAMLData{}, "", nil
	}
	text, err := readMetadata(path)
	if err != nil {
		return characterYAMLData{}, path, []Diagnostic{{Path: path, Message: fmt.Sprintf("read character.yaml: %v", err)}}
	}
	config, parsed := parseCharacterYAML(text)
	for index := range config.Subbanks {
		config.Subbanks[index].ID = fmt.Sprintf("subbank-%d", index)
		config.Subbanks[index].Source = path
	}
	var diagnostics []Diagnostic
	for _, item := range parsed {
		diagnostics = append(diagnostics, Diagnostic{Path: path, Line: item.Line, Message: item.Message})
	}
	return config, path, diagnostics
}

func parseCharacterYAML(text string) (characterYAMLData, []characterYAMLLineDiagnostic) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(stripYAMLDirective(text)), &document); err != nil {
		return characterYAMLData{}, []characterYAMLLineDiagnostic{{Message: err.Error()}}
	}
	var result characterYAMLData
	var diagnostics []characterYAMLLineDiagnostic
	if len(document.Content) == 0 {
		return result, diagnostics
	}
	root := document.Content[0]
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return result, diagnostics
	}
	for index := 0; index+1 < len(root.Content); index += 2 {
		keyNode, valueNode := root.Content[index], root.Content[index+1]
		switch strings.ToLower(strings.TrimSpace(keyNode.Value)) {
		case "name":
			if valueNode.Kind == yaml.ScalarNode {
				result.Name = strings.TrimSpace(scalarYAML(valueNode))
			}
		case "image":
			if valueNode.Kind == yaml.ScalarNode {
				result.Image = strings.TrimSpace(scalarYAML(valueNode))
			}
		case "portrait":
			if valueNode.Kind == yaml.ScalarNode {
				result.Portrait = strings.TrimSpace(scalarYAML(valueNode))
			}
		case "default_phonemizer":
			if valueNode.Kind == yaml.ScalarNode {
				result.DefaultPhonemizer = strings.TrimSpace(scalarYAML(valueNode))
			}
		case "use_filename_as_alias":
			if valueNode.Kind == yaml.ScalarNode {
				if enabled, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(scalarYAML(valueNode)))); err == nil {
					result.UseFilenameAsAlias = enabled
				} else {
					diagnostics = append(diagnostics, characterYAMLLineDiagnostic{Line: valueNode.Line, Message: fmt.Sprintf("invalid use_filename_as_alias %q", valueNode.Value)})
				}
			}
		case "subbanks":
			if valueNode.Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range valueNode.Content {
				subbank := Subbank{Order: len(result.Subbanks)}
				if item.Kind != yaml.MappingNode {
					continue
				}
				var toneNodes []*yaml.Node
				for field := 0; field+1 < len(item.Content); field += 2 {
					name := strings.ToLower(strings.TrimSpace(item.Content[field].Value))
					value := item.Content[field+1]
					switch name {
					case "color":
						if value.Kind == yaml.ScalarNode {
							subbank.Color = strings.TrimSpace(scalarYAML(value))
						}
					case "prefix":
						if value.Kind == yaml.ScalarNode {
							subbank.Prefix = scalarYAML(value)
						}
					case "suffix":
						if value.Kind == yaml.ScalarNode {
							subbank.Suffix = scalarYAML(value)
						}
					case "tone_ranges":
						if value.Kind == yaml.SequenceNode {
							toneNodes = value.Content
						} else if value.Kind == yaml.ScalarNode && scalarYAML(value) != "" {
							toneNodes = []*yaml.Node{value}
						}
					}
				}
				for _, toneNode := range toneNodes {
					if toneNode.Kind != yaml.ScalarNode {
						diagnostics = append(diagnostics, characterYAMLLineDiagnostic{Line: toneNode.Line, Message: fmt.Sprintf("invalid tone range %q", toneNode.Value)})
						continue
					}
					toneRange, err := parseCharacterToneRange(toneNode.Value)
					if err != nil {
						diagnostics = append(diagnostics, characterYAMLLineDiagnostic{Line: toneNode.Line, Message: err.Error()})
						continue
					}
					subbank.ToneRanges = append(subbank.ToneRanges, toneRange)
				}
				if len(subbank.ToneRanges) == 0 {
					subbank.ToneRanges = []ToneRange{{Low: -1 << 30, High: 1<<30 - 1}}
				}
				result.Subbanks = append(result.Subbanks, subbank)
			}
		}
	}
	return result, diagnostics
}

func stripYAMLDirective(text string) string {
	lines := strings.Split(text, "\n")
	filtered := lines[:0]
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSuffix(strings.TrimSpace(line), "\r"), "%YAML") {
			continue
		}
		filtered = append(filtered, line)
	}
	return strings.Join(filtered, "\n")
}

func scalarYAML(node *yaml.Node) string {
	if node == nil || node.Kind != yaml.ScalarNode || node.Tag == "!!null" {
		return ""
	}
	return node.Value
}

func parseCharacterToneRange(value string) (ToneRange, error) {
	value = strings.TrimSpace(value)
	if low, err := midi.ParseName(value); err == nil {
		return ToneRange{Low: low, High: low}, nil
	}
	for index := 1; index < len(value)-1; index++ {
		if value[index] != '-' {
			continue
		}
		low, lowErr := midi.ParseName(value[:index])
		high, highErr := midi.ParseName(value[index+1:])
		if lowErr == nil && highErr == nil && low <= high {
			return ToneRange{Low: low, High: high}, nil
		}
	}
	return ToneRange{}, fmt.Errorf("invalid tone range %q", value)
}

func (r ToneRange) Contains(tone string) bool {
	number, ok := toneNumber(tone)
	return ok && number >= r.Low && number <= r.High
}

func (s Subbank) ContainsTone(tone string) bool {
	if len(s.ToneRanges) == 0 {
		return true
	}
	for _, toneRange := range s.ToneRanges {
		if toneRange.Contains(tone) {
			return true
		}
	}
	return false
}
