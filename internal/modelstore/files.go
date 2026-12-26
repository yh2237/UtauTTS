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

type loadedModel[T any] struct {
	path     string
	modified time.Time
	size     int64
	value    *T
}

func Loader[T any](kind string, decode func([]byte) (*T, error)) func(language, path string) (*T, error) {
	var mu sync.Mutex
	loaded := map[string]loadedModel[T]{}
	return func(language, path string) (*T, error) {
		language = linguistics.NormalizeLanguage(language)
		if path == "" {
			id := DefaultID(kind, language)
			if path = defaultPath(id); path == "" {
				return nil, fmt.Errorf("%s model %q for %s not found", kind, id, language)
			}
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("load model %q: %w", path, err)
		}
		mu.Lock()
		defer mu.Unlock()
		if last := loaded[language]; last.value != nil && path == last.path && info.ModTime() == last.modified && info.Size() == last.size {
			return last.value, nil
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
		if modelKind != kind || modelLanguage != language {
			return nil, fmt.Errorf("%s: expected %s model for %s (got %s/%s)", path, kind, language, modelKind, modelLanguage)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		model, err := decode(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		loaded[language] = loadedModel[T]{path: path, modified: info.ModTime(), size: info.Size(), value: model}
		return model, nil
	}
}

func defaultPath(id string) string {
	if id == "" {
		return ""
	}
	for _, dir := range DefaultModelDirectories() {
		candidate := filepath.Join(dir, id+".safetensors")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
