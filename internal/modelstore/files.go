package modelstore

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/safetensors"
)

func DefaultModelDirectories() []string {
	var executable, current string
	if path, err := os.Executable(); err == nil {
		executable = path
	}
	if path, err := os.Getwd(); err == nil {
		current = path
	}
	return Directories(executable, current)
}

func Directories(executable, current string) []string {
	var directories []string
	if executable != "" {
		root := filepath.Dir(executable)
		if strings.EqualFold(filepath.Base(root), "tools") || strings.EqualFold(filepath.Base(root), "app") {
			root = filepath.Dir(root)
		}
		if packaged := filepath.Join(root, "models"); isDirectory(packaged) {
			directories = append(directories, packaged)
		}
	}
	if current != "" && len(directories) == 0 {
		directories = append(directories, filepath.Join(workspaceRoot(current), "models"))
	}
	return Unique(directories)
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func workspaceRoot(start string) string {
	current := filepath.Clean(start)
	for {
		if info, err := os.Stat(filepath.Join(current, "go.mod")); err == nil && !info.IsDir() {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return start
		}
		current = parent
	}
}

func Unique(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		absolute, err := filepath.Abs(value)
		if err != nil {
			continue
		}
		key := PathKey(absolute)
		if !seen[key] {
			seen[key] = true
			result = append(result, absolute)
		}
	}
	return result
}

func PathKey(path string) string {
	cleaned := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func Loader[T any](id, kind, language string, decode func([]byte) (*T, error)) func(string) (*T, error) {
	var mu sync.Mutex
	var last string
	var modified time.Time
	var size int64
	var value *T
	expectedKind := strings.ToLower(strings.TrimSpace(kind))
	expectedLanguage := linguistics.NormalizeLanguage(language)
	return func(path string) (*T, error) {
		if path == "" {
			for _, dir := range DefaultModelDirectories() {
				candidate := filepath.Join(dir, id+".safetensors")
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
					path = candidate
					break
				}
			}
			if path == "" {
				return nil, fmt.Errorf("%s model %q for %s not found", expectedKind, id, expectedLanguage)
			}
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("load model %q: %w", path, err)
		}
		mu.Lock()
		defer mu.Unlock()
		if value != nil && path == last && info.ModTime() == modified && info.Size() == size {
			return value, nil
		}
		meta, err := safetensors.ReadMetadata(path)
		if err != nil {
			return nil, err
		}
		modelKind := strings.ToLower(strings.TrimSpace(meta["kind"]))
		modelLanguage := ""
		if language := strings.TrimSpace(meta["language"]); language != "" {
			modelLanguage = linguistics.NormalizeLanguage(language)
		}
		if modelKind != expectedKind || modelLanguage != expectedLanguage {
			return nil, fmt.Errorf("%s: expected %s model for %s (got %s/%s)", path, expectedKind, expectedLanguage, modelKind, modelLanguage)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		model, err := decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		last, modified, size, value = path, info.ModTime(), info.Size(), model
		return model, nil
	}
}
