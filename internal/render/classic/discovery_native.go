//go:build !js

package classic

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func DefaultToolDirectories() []string {
	var executable, current string
	if path, err := os.Executable(); err == nil {
		executable = path
	}
	if path, err := os.Getwd(); err == nil {
		current = path
	}
	return defaultToolDirectories(executable, current)
}

func defaultToolDirectories(executable, current string) []string {
	var roots []string
	if executable != "" {
		dir := filepath.Dir(executable)
		if strings.EqualFold(filepath.Base(dir), "tools") || strings.EqualFold(filepath.Base(dir), "app") {
			dir = filepath.Dir(dir)
		}
		roots = append(roots, dir)
	}
	if current != "" {
		roots = append(roots, current)
		if ws := findWorkspaceRoot(current); ws != "" && ws != current {
			roots = append(roots, ws)
		}
	}
	return uniqueDirectories(roots)
}

// DiscoverToolsは指定ルート（空なら既定ルート）配下のresamplers/とwavtools/を再帰探索する。
func DiscoverTools(directories []string) ToolCatalog {
	roots := uniqueDirectories(directories)
	if len(roots) == 0 {
		roots = DefaultToolDirectories()
	}
	resamplers := scanToolFolder(roots, "resamplers", nil)
	for i := range resamplers {
		resamplers[i].Flags, resamplers[i].FlagsSource = discoverResamplerFlags(resamplers[i].Path)
	}
	reserved := map[string]bool{
		"convergence": true,
		"simple":      true,
	}
	wavtools := append(builtInWavtools(), scanToolFolder(roots, "wavtools", reserved)...)
	return ToolCatalog{
		Resamplers: resamplers,
		Wavtools:   wavtools,
	}
}

func scanToolFolder(roots []string, folderName string, reserved map[string]bool) []Tool {
	seenIDs := map[string]bool{}
	seenPaths := map[string]bool{}
	var found []Tool
	for _, root := range roots {
		baseDir := filepath.Join(root, folderName)
		info, err := os.Stat(baseDir)
		if err != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(baseDir, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			if !isToolExecutable(path, entry) {
				return nil
			}
			absPath, err := filepath.Abs(path)
			if err != nil {
				return nil
			}
			absKey := pathKey(absPath)
			if seenPaths[absKey] {
				return nil
			}
			rel, err := filepath.Rel(baseDir, path)
			if err != nil {
				return nil
			}
			id := filepath.ToSlash(rel)
			idKey := pathKey(id)
			if reserved[strings.ToLower(id)] || seenIDs[idKey] {
				return nil
			}
			seenIDs[idKey] = true
			seenPaths[absKey] = true
			found = append(found, Tool{
				ID:          id,
				DisplayName: id,
				Path:        absPath,
			})
			return nil
		})
	}
	sort.Slice(found, func(i, j int) bool {
		return strings.ToLower(found[i].ID) < strings.ToLower(found[j].ID)
	})
	assignDisplayNames(found)
	return found
}

// ベース名が一意なら見やすいファイル名を表示名にし、重複があるものだけ相対パスを残す。
func assignDisplayNames(tools []Tool) {
	counts := make(map[string]int, len(tools))
	for _, tool := range tools {
		base := strings.ToLower(filepath.Base(tool.ID))
		counts[base]++
	}
	for i := range tools {
		base := filepath.Base(tools[i].ID)
		if counts[strings.ToLower(base)] == 1 {
			tools[i].DisplayName = base
		}
	}
}

// Windowsはファイル名の大文字小文字を区別しない。ほかでは別のファイルとして扱う。
func pathKey(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func isToolExecutable(path string, entry fs.DirEntry) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if runtime.GOOS == "windows" {
		switch ext {
		case ".exe", ".bat", ".cmd":
			return true
		default:
			return false
		}
	}
	if windowsTool(path) {
		_, err := wineLauncher()
		return err == nil
	}
	if ext != ".sh" && ext != "" {
		return false
	}
	info, err := entry.Info()
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode()&0o111 != 0
}

func uniqueDirectories(directories []string) []string {
	seen := map[string]bool{}
	var result []string
	for _, dir := range directories {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			continue
		}
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			continue
		}
		key := pathKey(abs)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, abs)
	}
	return result
}

func findWorkspaceRoot(start string) string {
	dir, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
