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

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/modelstore"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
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

// ModelRoleStatusは、ある用途・言語のモデルが見つかったかどうかを表す。
type ModelRoleStatus struct {
	Kind      string `json:"kind"`
	Language  string `json:"language"`
	DefaultID string `json:"default_id,omitempty"`
	Found     bool   `json:"found"`
	ID        string `json:"id,omitempty"`
	Path      string `json:"path,omitempty"`
}

// DiscoverWithDefaultsは明示ディレクトリを優先し、同梱の既定ディレクトリも探索する。
func DiscoverWithDefaults(modelDirectories []string) *Catalog {
	directories := append(append([]string(nil), modelDirectories...), DefaultModelDirectories()...)
	models, err := DiscoverModels(directories)
	catalog := &Catalog{files: models}
	for _, m := range models {
		if m.Kind == modelstore.KindProsody {
			catalog.Models = append(catalog.Models, m)
		}
	}
	if err != nil {
		catalog.Problems = append(catalog.Problems, err.Error())
	}
	return catalog
}

func DiscoverModels(directories []string) ([]Model, error) {
	seenIDs, seenIDDirs, seenPaths := map[string]string{}, map[string]string{}, map[string]bool{}
	var result []Model
	var problems []error
	for _, directory := range modelstore.Unique(directories) {
		directoryKey := modelstore.PathKey(directory)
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
				rawKind := strings.TrimSpace(fields["kind"])
				kind := strings.ToLower(rawKind)
				rawLanguage := strings.TrimSpace(fields["language"])
				if kind == "timing" {
					continue
				}
				if !modelstore.ValidKind(kind) {
					problems = append(problems, fmt.Errorf("load model %q: invalid kind %q", path, rawKind))
					continue
				}
				if rawLanguage == "" {
					problems = append(problems, fmt.Errorf("load model %q: language is required", path))
					continue
				}
				language := linguistics.NormalizeLanguage(rawLanguage)
				if !linguistics.SupportsLanguage(language) {
					problems = append(problems, fmt.Errorf("load model %q: unsupported language %q", path, fields["language"]))
					continue
				}
				if kind == modelstore.KindProsody && !phoneprosody.Supports(language) {
					problems = append(problems, fmt.Errorf("load model %q: prosody safetensors models do not support language %q", path, language))
					continue
				}
				priorityText := strings.TrimSpace(fields["default_priority"])
				priority := 0
				if priorityText != "" {
					priority, err = strconv.Atoi(priorityText)
					if err != nil {
						problems = append(problems, fmt.Errorf("load model %q: invalid default_priority %q", path, priorityText))
						continue
					}
				}
				item = Model{
					ID: strings.TrimSpace(fields["id"]), DisplayName: strings.TrimSpace(fields["display_name"]),
					Description: fields["description"], Language: language, Kind: kind,
					DefaultPriority: priority, Mode: "safetensors", FrameContour: kind == modelstore.KindProsody,
				}
				if item.ID == "" || item.DisplayName == "" {
					problems = append(problems, fmt.Errorf("load model %q: id and display_name are required", path))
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
				item = Model{Kind: modelstore.KindProsody,
					ID: id, DisplayName: name, Description: loaded.Description, Path: path,
					Language: linguistics.NormalizeLanguage(loaded.Language),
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
				// 優先順位の高いディレクトリが下位ディレクトリの同じIDを意図的に上書きするのは正常。
				if seenIDDirs[key] == directoryKey {
					problems = append(problems, fmt.Errorf("duplicate model id %q in %q and %q", id, previous, path))
				}
				continue
			}
			seenIDs[key], seenIDDirs[key], seenPaths[modelstore.PathKey(path)] = path, directoryKey, true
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

func (catalog *Catalog) allFiles() []Model {
	if catalog == nil {
		return nil
	}
	if len(catalog.files) > 0 {
		return catalog.files
	}
	return catalog.Models
}

func (catalog *Catalog) Model(id string) (Model, bool) {
	for _, item := range catalog.Models {
		if item.ID == id || item.Path == id {
			return item, true
		}
	}
	return Model{}, false
}

// ModelForRoleは指定した用途と言語に合うモデルを優先順に1つ返す。
func (catalog *Catalog) ModelForRole(kind, language string) (Model, bool) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	language = linguistics.NormalizeLanguage(language)
	for _, item := range catalog.allFiles() {
		if strings.ToLower(strings.TrimSpace(item.Kind)) == kind &&
			linguistics.NormalizeLanguage(item.Language) == language {
			return item, true
		}
	}
	return Model{}, false
}

// RoleStatusは指定した用途と言語のモデルの有無とパスを返す。
func (catalog *Catalog) RoleStatus(role modelstore.Role) ModelRoleStatus {
	language := linguistics.NormalizeLanguage(role.Language)
	status := ModelRoleStatus{
		Kind: strings.ToLower(strings.TrimSpace(role.Kind)), Language: language, DefaultID: role.DefaultID,
	}
	if model, found := catalog.ModelForRole(role.Kind, language); found {
		status.Found, status.ID, status.Path = true, model.ID, model.Path
	}
	return status
}

// RoleStatusesは複数の用途・言語の状態をまとめて返す。
func (catalog *Catalog) RoleStatuses(roles []modelstore.Role) []ModelRoleStatus {
	result := make([]ModelRoleStatus, len(roles))
	for i, role := range roles {
		result[i] = catalog.RoleStatus(role)
	}
	return result
}

func DefaultModelDirectories() []string { return modelstore.DefaultModelDirectories() }

func (catalog *Catalog) DefaultTensorPath(kind, language string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	language = linguistics.NormalizeLanguage(language)
	for _, m := range catalog.allFiles() {
		if m.Mode == "safetensors" &&
			strings.ToLower(strings.TrimSpace(m.Kind)) == kind &&
			linguistics.NormalizeLanguage(m.Language) == language {
			return m.Path
		}
	}
	return ""
}
