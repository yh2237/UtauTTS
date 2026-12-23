package reference

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/refspeech"
)

// ReferenceDirはモデルのフォルダの下で、参照照合のモデル（参照TTSと特徴量のモデル）を置くフォルダ。
const ReferenceDir = "reference"

// ReferenceProviderInfoは参照TTSの種類。画面の一覧に使う。
type ReferenceProviderInfo struct {
	ID       string `json:"id"`
	Language string `json:"language"`
	Name     string `json:"display_name"`
}

// ReferenceProvidersは、モデルが入っている参照TTSを返す。
func ReferenceProviders(dir string) []ReferenceProviderInfo {
	if dir == "" {
		return nil
	}
	have := referenceFiles(dir)
	var providers []ReferenceProviderInfo
	for _, spec := range refspeech.Providers() {
		if have(spec.Weights) && (spec.SharedVoice == "" || have(spec.SharedVoice)) {
			providers = append(providers, ReferenceProviderInfo{ID: spec.ID, Language: spec.Language, Name: spec.Name})
		}
	}
	return providers
}

// referenceFilesは、参照照合のモデルのファイルがあるかを返す関数を作る。
// Web版は重みの代わりにinference.json（ONNX Runtime Webで読むモデルと声の名前）を置く。
func referenceFiles(dir string) func(name string) bool {
	var listed struct {
		Models []string `json:"models"`
		Voices []string `json:"voices"`
	}
	if data, err := os.ReadFile(filepath.Join(dir, "inference.json")); err == nil {
		_ = json.Unmarshal(data, &listed)
	}
	return func(name string) bool {
		if exists(filepath.Join(dir, name)) {
			return true
		}
		stem := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
		return slices.Contains(listed.Models, stem) || slices.Contains(listed.Voices, stem)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
