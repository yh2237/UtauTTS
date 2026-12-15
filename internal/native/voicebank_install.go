package native

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

type installVoicebankRequest struct {
	ZipPath string `json:"zip_path"`
	Name    string `json:"name,omitempty"`
}

var (
	maxVoicebankArchiveEntries       = 20000
	maxVoicebankArchiveBytes   int64 = 4 << 30
)

func (e *Engine) installVoicebank(data []byte) (any, error) {
	var request installVoicebankRequest
	if len(data) != 0 {
		if err := json.Unmarshal(data, &request); err != nil {
			return nil, fmt.Errorf("decode installVoicebank request: %w", err)
		}
	}
	zipPath := strings.TrimSpace(request.ZipPath)
	if zipPath == "" {
		return nil, fmt.Errorf("zip_path is required")
	}
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open voicebank archive: %w", err)
	}
	defer archive.Close()
	if len(archive.File) == 0 {
		return nil, fmt.Errorf("voicebank archive is empty")
	}
	if len(archive.File) > maxVoicebankArchiveEntries {
		return nil, fmt.Errorf("voicebank archive has too many entries: %d (at most %d)", len(archive.File), maxVoicebankArchiveEntries)
	}

	if err := os.MkdirAll(e.config.VoiceDir, 0o755); err != nil {
		return nil, fmt.Errorf("create voice directory: %w", err)
	}
	staging, err := os.MkdirTemp(e.config.VoiceDir, ".install-")
	if err != nil {
		return nil, fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	var extractedBytes int64
	for _, file := range archive.File {
		name := strings.Trim(strings.ReplaceAll(zipEntryName(file), "\\", "/"), "/")
		if name == "" {
			continue
		}
		relative, err := safeRelativePath(name)
		if err != nil {
			return nil, err
		}
		destination := filepath.Join(staging, relative)
		if !withinDirectory(staging, destination) {
			return nil, fmt.Errorf("archive entry escapes staging folder: %s", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(destination, 0o755); err != nil {
				return nil, fmt.Errorf("create folder %s: %w", destination, err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return nil, fmt.Errorf("create parent folder: %w", err)
		}
		remaining := maxVoicebankArchiveBytes - extractedBytes
		if remaining < 0 || file.UncompressedSize64 > uint64(remaining) {
			return nil, fmt.Errorf("voicebank archive expands beyond the %d byte limit", maxVoicebankArchiveBytes)
		}
		written, err := extractZipEntry(file, destination, remaining)
		if err != nil {
			return nil, err
		}
		extractedBytes += written
		if extractedBytes > maxVoicebankArchiveBytes {
			return nil, fmt.Errorf("voicebank archive expands beyond the %d byte limit", maxVoicebankArchiveBytes)
		}
	}

	bankRoot := findVoicebankRoot(staging)
	if !isVoicebankDirectory(bankRoot) {
		return nil, fmt.Errorf("archive does not contain a voicebank")
	}
	target := sanitizeDirectoryName(request.Name)
	if target == "" && bankRoot != staging {
		target = sanitizeDirectoryName(filepath.Base(bankRoot))
	}
	if target == "" {
		target = sanitizeDirectoryName(strings.TrimSuffix(filepath.Base(zipPath), filepath.Ext(zipPath)))
	}
	if target == "" {
		return nil, fmt.Errorf("could not determine voicebank folder name")
	}

	targetDir := filepath.Join(e.config.VoiceDir, target)
	previous, aside := "", ""
	if _, err := os.Lstat(targetDir); err == nil {
		aside, err = os.MkdirTemp(e.config.VoiceDir, ".previous-")
		if err != nil {
			return nil, fmt.Errorf("create backup directory: %w", err)
		}
		previous = filepath.Join(aside, target)
		if err := os.Rename(targetDir, previous); err != nil {
			_ = os.RemoveAll(aside)
			return nil, fmt.Errorf("move existing voicebank folder: %w", err)
		}
	}
	restorePrevious := func() error {
		if previous == "" {
			return nil
		}
		return os.Rename(previous, targetDir)
	}
	discardAside := func() {
		if aside != "" {
			_ = os.RemoveAll(aside)
		}
	}
	if err := os.Rename(bankRoot, targetDir); err != nil {
		restoreErr := restorePrevious()
		if restoreErr == nil {
			discardAside()
		}
		if restoreErr != nil {
			return nil, fmt.Errorf("place voicebank folder: %w (restore previous voicebank from %s: %v)", err, previous, restoreErr)
		}
		return nil, fmt.Errorf("place voicebank folder: %w", err)
	}
	if err := e.reload(); err != nil {
		cleanupErr := os.RemoveAll(targetDir)
		restoreErr := restorePrevious()
		if restoreErr == nil {
			discardAside()
		}
		if restoreErr != nil {
			return nil, fmt.Errorf("reload voicebanks: %w (remove new voicebank: %v; restore previous voicebank from %s: %v)", err, cleanupErr, previous, restoreErr)
		}
		if cleanupErr != nil {
			return nil, fmt.Errorf("reload voicebanks: %w (remove new voicebank: %v)", err, cleanupErr)
		}
		return nil, err
	}
	discardAside()
	return map[string]any{"installed": target, "voicebanks": e.voicebankList()}, nil
}

func isVoicebankDirectory(dir string) bool {
	for _, name := range []string{"oto.ini", "dsconfig.yaml"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func findVoicebankRoot(root string) string {
	best := ""
	bestDepth := -1
	bestPlayable := ""
	bestPlayableDepth := -1
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		playable := false
		switch strings.ToLower(info.Name()) {
		case "oto.ini", "dsconfig.yaml":
			playable = true
		case "character.txt", "character.yaml", "character.yml":
		default:
			return nil
		}
		dir := filepath.Dir(path)
		depth := 1
		if relative, relErr := filepath.Rel(root, dir); relErr == nil && relative != "." {
			depth = strings.Count(filepath.ToSlash(relative), "/") + 1
		}
		if best == "" || depth < bestDepth {
			best = dir
			bestDepth = depth
		}
		if playable && (bestPlayable == "" || depth < bestPlayableDepth) {
			bestPlayable = dir
			bestPlayableDepth = depth
		}
		return nil
	})
	if bestPlayable != "" {
		return bestPlayable
	}
	if best != "" {
		return best
	}
	return root
}

// UTAU音源ZIPの慣習に合わせ、UTF-8フラグがなければShift_JISとして復号する。
func zipEntryName(file *zip.File) string {
	name := file.Name
	if file.NonUTF8 {
		if decoded, _, err := transform.String(japanese.ShiftJIS.NewDecoder(), name); err == nil {
			name = decoded
		}
	}
	return name
}

func sanitizeDirectoryName(value string) string {
	cleaned := strings.Trim(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"), "/")
	if cleaned == "" {
		return ""
	}
	if strings.Contains(cleaned, "/") {
		cleaned = filepath.Base(cleaned)
	}
	if cleaned == "." || cleaned == ".." {
		return ""
	}
	return cleaned
}

func safeRelativePath(name string) (string, error) {
	cleaned := filepath.Clean(filepath.FromSlash(name))
	if cleaned == "." || filepath.IsAbs(cleaned) {
		return "", fmt.Errorf("invalid archive entry: %s", name)
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive entry escapes voicebank folder: %s", name)
	}
	return cleaned, nil
}

func withinDirectory(root, target string) bool {
	rootAbsolute, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	targetAbsolute, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(rootAbsolute, targetAbsolute)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func extractZipEntry(file *zip.File, destination string, limit int64) (int64, error) {
	source, err := file.Open()
	if err != nil {
		return 0, fmt.Errorf("open entry %s: %w", file.Name, err)
	}
	defer source.Close()
	target, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, fmt.Errorf("create %s: %w", destination, err)
	}
	written, copyErr := io.Copy(target, io.LimitReader(source, limit+1))
	closeErr := target.Close()
	if copyErr != nil {
		_ = os.Remove(destination)
		return 0, fmt.Errorf("write %s: %w", destination, copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return 0, fmt.Errorf("write %s: %w", destination, closeErr)
	}
	if written > limit {
		_ = os.Remove(destination)
		return 0, fmt.Errorf("archive entry %s exceeds the remaining size limit", file.Name)
	}
	return written, nil
}
