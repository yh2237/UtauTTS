// Package pluginは、同梱と追加の抑揚モデルを探す。
package plugin

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/modelstore"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/safetensors"
)

type Model struct {
	Kind             string `json:"kind"`
	ID               string `json:"id"`
	DisplayName      string `json:"display_name"`
	Description      string `json:"description,omitempty"`
	Language         string `json:"language,omitempty"`
	Path             string `json:"path"`
	Version          int    `json:"version"`
	FeatureVersion   int    `json:"feature_version"`
	Mode             string `json:"mode"`
	SHA256           string `json:"sha256"`
	DefaultPriority  int    `json:"default_priority,omitempty"`
	RequiresFeatures bool   `json:"requires_features,omitempty"`
	FrameContour     bool   `json:"frame_contour,omitempty"`
}

type Catalog struct {
	files    []Model
	Problems []string `json:"problems,omitempty"`
	Models   []Model
}

const EnglishProsodyID = "english-prosody-v5"

// DiscoverWithDefaultsは明示ディレクトリを優先し、同梱の既定ディレクトリも探索する。
func DiscoverWithDefaults(modelDirectories []string) *Catalog {
	directories := append(append([]string(nil), modelDirectories...), DefaultModelDirectories()...)
	models, err := DiscoverModels(directories)
	catalog := &Catalog{files: models}
	for _, m := range models {
		if m.Kind == "prosody" {
			catalog.Models = append(catalog.Models, m)
		}
	}
	if err != nil {
		catalog.Problems = append(catalog.Problems, err.Error())
	}
	return catalog
}

func DiscoverModels(directories []string) ([]Model, error) {
	seenIDs, seenPaths := map[string]string{}, map[string]bool{}
	var result []Model
	var problems []error
	for _, directory := range modelstore.Unique(directories) {
		entries, err := os.ReadDir(directory)
		if err != nil {
			if !os.IsNotExist(err) {
				problems = append(problems, fmt.Errorf("read model directory %q: %w", directory, err))
			}
			continue
		}
		for _, entry := range entries {
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if entry.IsDir() || (ext != ".json" && ext != ".safetensors") {
				continue
			}
			path, err := filepath.Abs(filepath.Join(directory, entry.Name()))
			if err != nil || seenPaths[modelstore.PathKey(path)] {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				problems = append(problems, fmt.Errorf("read model %q: %w", path, err))
				continue
			}
			var item Model
			if ext == ".safetensors" {
				fields, err := safetensors.ReadMetadata(path)
				if err != nil {
					problems = append(problems, fmt.Errorf("load model %q: %w", path, err))
					continue
				}
				priority, _ := strconv.Atoi(fields["default_priority"])
				item = Model{ID: fields["id"], DisplayName: fields["display_name"], Language: fields["language"], Kind: fields["kind"], DefaultPriority: priority, Mode: "safetensors", FrameContour: fields["kind"] == "prosody"}
				if item.Language == "" || (item.Kind != "prosody" && item.Kind != "acoustic" && item.Kind != "timing") {
					continue
				}
			} else {
				// 抑揚モデル以外のJSON（マニフェスト等）を除外するため、まず先頭の必須キーを確認する。
				if !strings.Contains(string(data[:min(len(data), 4096)]), `"display_name"`) {
					var identity struct {
						ID          string `json:"id"`
						DisplayName string `json:"display_name"`
					}
					if err := json.Unmarshal(data, &identity); err != nil {
						problems = append(problems, fmt.Errorf("decode model %q: %w", path, err))
						continue
					}
					if strings.TrimSpace(identity.ID) == "" || strings.TrimSpace(identity.DisplayName) == "" {
						continue
					}
				}
				loaded, err := prosody.LoadModel(path)
				if err != nil {
					problems = append(problems, fmt.Errorf("load model %q: %w", path, err))
					continue
				}
				id := strings.TrimSpace(loaded.ID)
				name := strings.TrimSpace(loaded.DisplayName)
				if id == "" || name == "" {
					continue
				}
				item = Model{Kind: "prosody",
					ID: id, DisplayName: name, Description: loaded.Description, Path: path,
					Language: loaded.Language,
					Version:  loaded.Version, FeatureVersion: loaded.FeatureVersion, Mode: loaded.Mode,
					DefaultPriority:  loaded.DefaultPriority,
					RequiresFeatures: loaded.RequiresExternalFeatures(), FrameContour: loaded.HasFrameContour(),
				}
			}
			id := item.ID
			if id == "" || item.DisplayName == "" {
				continue
			}
			item.Path = path
			item.SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
			key := strings.ToLower(id)
			if previous, exists := seenIDs[key]; exists {
				problems = append(problems, fmt.Errorf("duplicate model id %q in %q and %q", id, previous, path))
				continue
			}
			seenIDs[key], seenPaths[modelstore.PathKey(path)] = path, true
			result = append(result, item)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].DefaultPriority != result[j].DefaultPriority {
			return result[i].DefaultPriority > result[j].DefaultPriority
		}
		return result[i].DisplayName < result[j].DisplayName
	})
	return result, errors.Join(problems...)
}

func (catalog *Catalog) Model(id string) (Model, bool) {
	for _, item := range catalog.Models {
		if item.ID == id || item.Path == id {
			return item, true
		}
	}
	return Model{}, false
}

func DefaultModelDirectories() []string { return modelstore.DefaultModelDirectories() }

func (catalog *Catalog) DefaultTensorPath(kind, language string) string {
	if catalog != nil {
		for _, m := range catalog.files {
			if m.Mode == "safetensors" && m.Kind == kind && m.Language == language {
				return m.Path
			}
		}
	}
	return ""
}
