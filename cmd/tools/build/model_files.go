package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plugin"
	"github.com/yh2237/UtauTTS/internal/safetensors"
)

const (
	modelKindProsody  = "prosody"
	modelKindAcoustic = "acoustic"
	modelKindTiming   = "timing"
)

var modelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type modelFile struct {
	Name            string   `json:"-"`
	ID              string   `json:"id"`
	DisplayName     string   `json:"display_name"`
	Kind            string   `json:"kind"`
	Language        string   `json:"language"`
	DefaultPriority int      `json:"default_priority"`
	License         string   `json:"license"`
	LicenseNotices  []string `json:"license_notices"`
	LicenseNotice   string   `json:"license_notice"` // 旧い形式
}

// listModelFilesは、dirの直下にあるモデル（JSONとsafetensors）のパスを名前順に返す。
func listModelFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !entry.IsDir() && (ext == ".json" || ext == ".safetensors") {
			paths = append(paths, filepath.Join(dir, entry.Name()))
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no model files found under %s; install models with `go run ./cmd/tools/build install-model`", dir)
	}
	return paths, nil
}

func copyModelFiles(srcDir, dstDir string) ([]string, error) {
	if _, err := validateModelDirectory(srcDir); err != nil {
		return nil, err
	}
	return copyModelFilesOnly(srcDir, dstDir)
}

func copyModelFilesOnly(srcDir, dstDir string) ([]string, error) {
	paths, err := listModelFiles(srcDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = filepath.Base(path)
		if err := copyFile(path, filepath.Join(dstDir, names[i])); err != nil {
			return nil, err
		}
	}
	return names, nil
}

func readModelFile(path string) (modelFile, error) {
	model := modelFile{Name: filepath.Base(path)}
	if strings.EqualFold(filepath.Ext(path), ".safetensors") {
		fields, err := safetensors.ReadMetadata(path)
		if err != nil {
			return model, err
		}
		model.ID = strings.TrimSpace(fields["id"])
		model.DisplayName = strings.TrimSpace(fields["display_name"])
		model.Kind = strings.ToLower(strings.TrimSpace(fields["kind"]))
		if language := strings.TrimSpace(fields["language"]); language != "" {
			model.Language = linguistics.NormalizeLanguage(language)
		}
		model.License, model.LicenseNotices = fields["license"], strings.Fields(fields["license_notices"])
		if priority := fields["default_priority"]; priority != "" {
			if model.DefaultPriority, err = strconv.Atoi(priority); err != nil {
				return model, fmt.Errorf("invalid default_priority: %q", priority)
			}
		}
		return model, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return model, err
	}
	if err := json.Unmarshal(data, &model); err != nil {
		return model, fmt.Errorf("invalid model JSON: %w", err)
	}
	// kindとlanguageのないJSONは、日本語の抑揚モデルとして扱う。
	model.ID, model.DisplayName = strings.TrimSpace(model.ID), strings.TrimSpace(model.DisplayName)
	model.Kind = cmp.Or(strings.ToLower(strings.TrimSpace(model.Kind)), modelKindProsody)
	model.Language = linguistics.NormalizeLanguage(model.Language)
	if len(model.LicenseNotices) == 0 && model.LicenseNotice != "" {
		model.LicenseNotices = []string{model.LicenseNotice}
	}
	return model, nil
}

func (m modelFile) validate() error {
	if !modelIDPattern.MatchString(m.ID) {
		return fmt.Errorf("invalid model id: %q", m.ID)
	}
	if strings.TrimSpace(m.DisplayName) == "" {
		return errors.New("display_name is required")
	}
	kind := strings.ToLower(strings.TrimSpace(m.Kind))
	if !slices.Contains([]string{modelKindProsody, modelKindAcoustic, modelKindTiming}, kind) {
		return fmt.Errorf("unknown model kind: %q", m.Kind)
	}
	rawLanguage := strings.TrimSpace(m.Language)
	if rawLanguage == "" {
		return errors.New("language is required")
	}
	language := linguistics.NormalizeLanguage(rawLanguage)
	if !slices.Contains([]string{
		linguistics.LanguageJapanese, linguistics.LanguageEnglish, linguistics.LanguageChinese,
		linguistics.LanguageSpanish, linguistics.LanguagePortuguese,
	}, language) {
		return fmt.Errorf("unsupported model language: %q", m.Language)
	}
	if kind == modelKindProsody && strings.EqualFold(filepath.Ext(m.Name), ".safetensors") && !phoneprosody.Supports(language) {
		return fmt.Errorf("prosody safetensors models do not support language %q", language)
	}
	return m.validateLicense()
}

func readModelFiles(dir string) ([]modelFile, error) {
	paths, err := listModelFiles(dir)
	if err != nil {
		return nil, err
	}
	models := make([]modelFile, len(paths))
	seenIDs := map[string]string{}
	for i, path := range paths {
		if models[i], err = readModelFile(path); err == nil {
			err = models[i].validate()
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		key := strings.ToLower(models[i].ID)
		if previous, exists := seenIDs[key]; exists {
			return nil, fmt.Errorf("%s: duplicate model id %q (also in %s)", path, models[i].ID, previous)
		}
		seenIDs[key] = path
	}
	return models, nil
}

// validateModelDirectoryは、ビルドに必要なモデルのメタデータ・ライセンス・必須用途を検証する。
func validateModelDirectory(dir string) ([]modelFile, error) {
	models, err := readModelFiles(dir)
	if err != nil {
		return nil, err
	}
	for _, role := range plugin.RequiredModelRoles() {
		if _, err := defaultModel(models, role.Kind, role.Language); err != nil {
			if role.DefaultID != "" {
				return nil, fmt.Errorf("required model is missing under %s: %w (expected %s)", dir, err, role.DefaultID)
			}
			return nil, fmt.Errorf("required model is missing under %s: %w", dir, err)
		}
	}
	return models, nil
}

func defaultModel(models []modelFile, kind, language string) (modelFile, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	language = linguistics.NormalizeLanguage(language)
	var best modelFile
	for _, model := range models {
		if strings.EqualFold(strings.TrimSpace(model.Kind), kind) &&
			linguistics.NormalizeLanguage(model.Language) == language &&
			(best.ID == "" || model.DefaultPriority > best.DefaultPriority) {
			best = model
		}
	}
	if best.ID == "" {
		return best, fmt.Errorf("no %s model for %s", kind, language)
	}
	return best, nil
}
