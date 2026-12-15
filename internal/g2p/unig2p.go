package g2p

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	unig2p "github.com/yh2237/unig2p-go"

	"github.com/yh2237/UtauTTS/internal/runtimepath"
)

const uniG2PModelDirectory = "unig2p-v0.1.0"

type OverrideRule = unig2p.OverrideRule

var uniG2PModels = struct {
	sync.Mutex
	models map[string]*unig2p.Model
}{models: map[string]*unig2p.Model{}}

func resolveUniG2PModelDirectory(explicit string) (string, bool) {
	path, err := runtimepath.Find(strings.TrimSpace(explicit), uniG2PModelDirectory, true)
	if err != nil {
		return "", false
	}
	for _, name := range []string{"model.json", "model.safetensors"} {
		info, err := os.Stat(filepath.Join(path, name))
		if err != nil || !info.Mode().IsRegular() {
			return "", false
		}
	}
	return path, true
}

func loadUniG2PModel(path string) (*unig2p.Model, error) {
	uniG2PModels.Lock()
	defer uniG2PModels.Unlock()
	if model := uniG2PModels.models[path]; model != nil {
		return model, nil
	}
	model, err := unig2p.Load(path)
	if err != nil {
		return nil, err
	}
	uniG2PModels.models[path] = model
	return model, nil
}

// PredictUniG2Pは利用可能なUniG2Pモデルで読みを生成する。モデルがなければusedをfalseで返す。
func PredictUniG2P(ctx context.Context, input Input, lang, format string, overrides []OverrideRule) (reading string, used bool, err error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
	}
	path, ok := resolveUniG2PModelDirectory(input.UniG2PModelPath)
	if !ok {
		return "", false, nil
	}
	model, err := loadUniG2PModel(path)
	if err != nil {
		return "", false, fmt.Errorf("load UniG2P model: %w", err)
	}
	reading, err = model.Predict(input.Text, lang, format, overrides)
	if err != nil {
		return "", false, err
	}
	return reading, true, nil
}

// ClearUniG2PModelsは読み込み済みのUniG2Pモデルを解放する。
func ClearUniG2PModels() {
	uniG2PModels.Lock()
	defer uniG2PModels.Unlock()
	for path, model := range uniG2PModels.models {
		_ = model.Close()
		delete(uniG2PModels.models, path)
	}
}
