package main

import (
	"archive/zip"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yh2237/UtauTTS/internal/updatelock"
)

var logPath = filepath.Join(os.TempDir(), "utautts-updater.log")

const defaultPreservePaths = "voice,resamplers,wavtools,Dependencies,config.ini,models"

func logf(format string, args ...any) {
	line := fmt.Sprintf("[%s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
	if file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		_, _ = file.WriteString(line)
		_ = file.Close()
	}
	fmt.Print(line)
}

func main() {
	target := flag.String("target", "", "package root directory to update")
	downloadURL := flag.String("url", "", "zip download URL")
	zipFlag := flag.String("zip", "", "local zip file to install; skips download when set")
	deleteZip := flag.Bool("delete-zip", false, "delete the local zip after staging (for application-owned temporary downloads)")
	pid := flag.Int("pid", 0, "PID of the running GUI to wait for before replacing files")
	version := flag.String("version", "", "incoming release tag (diagnostics)")
	lockToken := flag.String("lock-token", "", "internal: token of the pending update lock")
	preserveFlag := flag.String("preserve", defaultPreservePaths, "comma-separated relative paths kept from the old install")
	elevated := flag.Bool("elevated", false, "internal: updater was relaunched with administrator privileges")
	prepare := flag.Bool("prepare", false, "download only the files that differ from the target into <target>.stage, then exit")
	staged := flag.Bool("staged", false, "install the package prepared in <target>.stage by -prepare")
	flag.Parse()

	var preserve []string
	for _, part := range strings.Split(*preserveFlag, ",") {
		if part = strings.TrimSpace(part); part != "" {
			preserve = append(preserve, part)
		}
	}
	if *prepare {
		if *target == "" || *downloadURL == "" {
			logf("usage: utautts-updater -prepare -target <dir> -url <zip-url>")
			os.Exit(2)
		}
		if err := runPrepare(*target, *downloadURL, preserve); err != nil {
			logf("delta update preparation failed: %v", err)
			os.Exit(1)
		}
		return
	}
	if *target == "" || (*downloadURL == "" && *zipFlag == "" && !*staged) {
		logf("usage: utautts-updater -target <dir> (-url <zip-url> | -zip <file> | -staged) [-pid <pid>] [-version <tag>]")
		os.Exit(2)
	}

	ok := true
	var updateErr error
	lockOwned := false
	claimedToken := strings.TrimSpace(*lockToken)
	var lockErr error
	if claimedToken == "" {
		claimedToken, lockErr = updatelock.Acquire(*target, *version, os.Getpid())
	} else {
		lockErr = updatelock.WriteWithToken(*target, *version, os.Getpid(), claimedToken)
	}
	if lockErr != nil {
		ok = false
		updateErr = lockErr
		logf("update lock failed: %v", lockErr)
	} else {
		lockOwned = true
		if !*elevated {
			args := append([]string{}, os.Args[1:]...)
			args = append(args, "-elevated")
			if strings.TrimSpace(*lockToken) == "" {
				args = append(args, "-lock-token", claimedToken)
			}
			relaunched, err := relaunchElevatedIfNeeded(*target, args)
			if err != nil {
				ok = false
				updateErr = err
				logf("administrator elevation failed: %v", err)
			} else if relaunched {
				return
			}
		}
	}
	if ok {
		if err := run(*target, *downloadURL, *zipFlag, *staged, *pid, *version, preserve, *deleteZip); err != nil {
			ok = false
			updateErr = err
			logf("update failed: %v", err)
		}
	}
	releaseLock := func() {
		if !lockOwned {
			return
		}
		lockOwned = false
		if err := updatelock.Release(*target, claimedToken); err != nil {
			logf("removing update lock failed: %v", err)
		}
	}
	if !lockOwned {
		if *pid > 0 {
			notifyUpdateFailure(updateErr)
		}
		os.Exit(1)
	}
	if !ok {
		releaseLock()
		if *pid > 0 {
			notifyUpdateFailure(updateErr)
		}
	}
	launchApp(*target)
	releaseLock()
	if !ok {
		os.Exit(1)
	}
}

func detachFromTarget(target string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	cwd = filepath.Clean(cwd)
	target = filepath.Clean(target)
	if cwd != target && !strings.HasPrefix(cwd, target+string(os.PathSeparator)) {
		return nil
	}
	if err := os.Chdir(filepath.Dir(target)); err != nil {
		return fmt.Errorf("cannot detach working directory from target: %w", err)
	}
	logf("working directory moved to %s", filepath.Dir(target))
	return nil
}

func run(target, url, zipPath string, staged bool, pid int, version string, preserve []string, deleteLocalZip bool) error {
	logf("utautts-updater start: target=%s version=%s", target, version)
	absolute, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	target = absolute
	if cwd, err := os.Getwd(); err == nil {
		logf("working directory: %s", cwd)
	}
	if err := detachFromTarget(target); err != nil {
		return err
	}

	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return fmt.Errorf("target directory is not a directory: %s", target)
	}

	stage := target + ".stage"
	old := target + ".old"

	downloaded := !staged && zipPath == ""
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
		if (downloaded || (deleteLocalZip && keepStage)) && zipPath != "" {
			if err := os.Remove(zipPath); err != nil && !os.IsNotExist(err) {
				logf("removing temporary archive failed: %v", err)
			}
		}
	}()
	if staged {
		if !packageLooksValid(stage) {
			return fmt.Errorf("prepared stage is missing or incomplete: %s", stage)
		}
		logf("using prepared stage: %s", stage)
	} else {
		if downloaded {
			started := time.Now()
			zipPath = filepath.Join(os.TempDir(), "utautts-update-"+sanitizeToken(version)+".zip")
			if err := download(url, zipPath); err != nil {
				return err
			}
			logf("download completed in %s", time.Since(started).Round(time.Millisecond))
		} else {
			logf("using local archive: %s", zipPath)
			if info, err := os.Stat(zipPath); err != nil || info.IsDir() {
				return fmt.Errorf("local archive is not a file: %s", zipPath)
			}
		}
		started := time.Now()
		if err := os.RemoveAll(stage); err != nil {
			return err
		}
		if err := extractZip(zipPath, stage); err != nil {
			return err
		}
		if err := normalizeStage(stage); err != nil {
			return err
		}
		logf("archive staged in %s", time.Since(started).Round(time.Millisecond))
	}
	if !waitForExit(pid, 5*time.Minute) {
		return fmt.Errorf("parent process %d did not exit within timeout", pid)
	}
	started := time.Now()
	preservedModels := false
	for _, rel := range preserve {
		if clean, err := safePreservePath(rel); err == nil && filepath.ToSlash(clean) == "models" {
			preservedModels = true
		}
		if err := preservePath(target, stage, rel); err != nil {
			return fmt.Errorf("preserve %s: %w", rel, err)
		}
	}
	if !preservedModels {
		if err := mergeUserModels(target, stage); err != nil {
			return fmt.Errorf("preserve models: %w", err)
		}
	}
	logf("user files preserved in %s", time.Since(started).Round(time.Millisecond))
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	started = time.Now()
	if err := replaceInstall(target, stage, old); err != nil {
		return err
	}
	keepStage = true
	logf("install replaced in %s", time.Since(started).Round(time.Millisecond))
	if runtime.GOOS != "windows" || !fileExists(filepath.Join(target, "utautts.exe")) {
		if err := retry(20, 500*time.Millisecond, func() error {
			return os.RemoveAll(old)
		}); err != nil {
			logf("removing old install backup failed (left at %s): %v", old, err)
		}
	} else {
		logf("old install cleanup deferred until launcher starts: %s", old)
	}
	logf("update applied to %s", target)
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func replaceInstall(target, stage, old string) error {
	if err := os.Rename(target, old); err == nil {
		if err := os.Rename(stage, target); err != nil {
			if restoreErr := os.Rename(old, target); restoreErr != nil {
				return errors.Join(fmt.Errorf("move new install into place: %w", err), fmt.Errorf("restore old install: %w", restoreErr))
			}
			return fmt.Errorf("move new install into place: %w", err)
		}
		return nil
	} else if runtime.GOOS != "windows" {
		return fmt.Errorf("move current install aside: %w", err)
	} else {
		logf("install directory cannot be renamed (%v); replacing its contents", err)
	}
	return replaceInstallContents(target, stage, old)
}

func replaceInstallContents(target, stage, old string) error {
	if err := os.Mkdir(old, 0o755); err != nil {
		return fmt.Errorf("create install backup: %w", err)
	}
	current, err := os.ReadDir(target)
	if err != nil {
		return err
	}
	staged, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	movedOld := make([]string, 0, len(current))
	movedNew := make([]string, 0, len(staged))
	rollback := func(cause error) error {
		var failures []error
		for index := len(movedNew) - 1; index >= 0; index-- {
			name := movedNew[index]
			if err := os.Rename(filepath.Join(target, name), filepath.Join(stage, name)); err != nil {
				failures = append(failures, fmt.Errorf("restore staged %s: %w", name, err))
			}
		}
		for index := len(movedOld) - 1; index >= 0; index-- {
			name := movedOld[index]
			if err := os.Rename(filepath.Join(old, name), filepath.Join(target, name)); err != nil {
				failures = append(failures, fmt.Errorf("restore installed %s: %w", name, err))
			}
		}
		if len(failures) == 0 {
			_ = os.Remove(old)
		}
		return errors.Join(append([]error{cause}, failures...)...)
	}
	for _, entry := range current {
		name := entry.Name()
		if err := os.Rename(filepath.Join(target, name), filepath.Join(old, name)); err != nil {
			return rollback(fmt.Errorf("move installed %s aside: %w", name, err))
		}
		movedOld = append(movedOld, name)
	}
	for _, entry := range staged {
		name := entry.Name()
		if err := os.Rename(filepath.Join(stage, name), filepath.Join(target, name)); err != nil {
			return rollback(fmt.Errorf("install %s: %w", name, err))
		}
		movedNew = append(movedNew, name)
	}
	if err := os.Remove(stage); err != nil {
		logf("removing empty stage failed: %v", err)
	}
	return nil
}

func retry(attempts int, delay time.Duration, fn func() error) error {
	var err error
	for attempt := 0; attempt < attempts; attempt++ {
		if err = fn(); err == nil {
			return nil
		}
		if attempt+1 < attempts {
			time.Sleep(delay)
		}
	}
	return err
}

func waitForExit(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !updatelock.ProcessAlive(pid) {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

func download(url, dest string) error {
	logf("downloading %s", url)
	client := &http.Client{Timeout: 20 * time.Minute}
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "UtauTTS-updater")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned %s", response.Status)
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	written, copyErr := io.Copy(out, response.Body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(dest)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	logf("downloaded %d bytes to %s", written, dest)
	return nil
}

const maxSymlinkTargetBytes = 4096

func extractZip(zipPath, dest string) error {
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer reader.Close()
	dest = filepath.Clean(dest)
	for _, file := range reader.File {
		name := strings.ReplaceAll(file.Name, "\\", "/")
		path := filepath.Join(dest, name)
		if path != dest && !strings.HasPrefix(path, dest+string(os.PathSeparator)) {
			return fmt.Errorf("zip entry escapes destination: %s", name)
		}
		if file.Mode()&os.ModeSymlink != 0 {
			if err := extractSymlinkEntry(file, dest, path); err != nil {
				return err
			}
			continue
		}
		if file.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			if err := ensureDir(path); err != nil {
				return err
			}
			continue
		}
		if err := ensureDir(filepath.Dir(path)); err != nil {
			return err
		}
		if err := removeExistingEntry(path); err != nil {
			return err
		}
		in, err := file.Open()
		if err != nil {
			return err
		}
		mode := file.Mode().Perm()
		if mode == 0 {
			mode = 0o644
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			_ = in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		_ = in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if err := os.Chmod(path, mode); err != nil {
			return err
		}
	}
	return nil
}

func extractSymlinkEntry(file *zip.File, dest, path string) error {
	in, err := file.Open()
	if err != nil {
		return err
	}
	targetBytes, readErr := io.ReadAll(io.LimitReader(in, maxSymlinkTargetBytes+1))
	closeErr := in.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	if len(targetBytes) > maxSymlinkTargetBytes {
		return fmt.Errorf("zip symlink target is too long: %s", file.Name)
	}
	target := string(targetBytes)
	if err := validateSymlinkTarget(dest, path, target); err != nil {
		return fmt.Errorf("zip symlink %s: %w", file.Name, err)
	}
	if err := ensureDir(filepath.Dir(path)); err != nil {
		return err
	}
	if err := removeExistingEntry(path); err != nil {
		return err
	}
	if err := os.Symlink(target, path); err != nil {
		return fmt.Errorf("create symlink %s -> %s: %w", file.Name, target, err)
	}
	return nil
}

func validateSymlinkTarget(dest, entryPath, target string) error {
	if target == "" || strings.ContainsRune(target, 0) {
		return fmt.Errorf("invalid link target %q", target)
	}
	portable := strings.ReplaceAll(target, `\`, "/")
	hasWindowsVolume := len(portable) >= 2 &&
		((portable[0] >= 'a' && portable[0] <= 'z') || (portable[0] >= 'A' && portable[0] <= 'Z')) &&
		portable[1] == ':'
	if strings.HasPrefix(portable, "/") || path.IsAbs(portable) ||
		filepath.IsAbs(target) || filepath.VolumeName(target) != "" || hasWindowsVolume {
		return fmt.Errorf("link target must be relative: %q", target)
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(entryPath), filepath.FromSlash(portable)))
	if resolved != dest && !strings.HasPrefix(resolved, dest+string(os.PathSeparator)) {
		return fmt.Errorf("link target escapes destination: %q", target)
	}
	return nil
}

func removeExistingEntry(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.IsDir() {
		return os.RemoveAll(path)
	}
	return os.Remove(path)
}

func ensureDir(path string) error {
	if info, err := os.Lstat(path); err == nil {
		if info.IsDir() {
			return nil
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return os.MkdirAll(path, 0o755)
}

func normalizeStage(stage string) error {
	if packageLooksValid(stage) {
		return nil
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		return fmt.Errorf("stage does not look like a UtauTTS package: %s", stage)
	}
	inner := filepath.Join(stage, entries[0].Name())
	if !packageLooksValid(inner) {
		return fmt.Errorf("stage does not look like a UtauTTS package: %s", stage)
	}
	innerEntries, err := os.ReadDir(inner)
	if err != nil {
		return err
	}
	for _, entry := range innerEntries {
		if err := os.Rename(filepath.Join(inner, entry.Name()), filepath.Join(stage, entry.Name())); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(inner); err != nil {
		return err
	}
	return validateStageSymlinks(stage)
}

func validateStageSymlinks(stage string) error {
	stage = filepath.Clean(stage)
	return filepath.WalkDir(stage, func(entryPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink == 0 {
			return nil
		}
		target, err := os.Readlink(entryPath)
		if err != nil {
			return err
		}
		if err := validateSymlinkTarget(stage, entryPath, target); err != nil {
			return fmt.Errorf("stage symlink %s: %w", entryPath, err)
		}
		return nil
	})
}

func packageLooksValid(dir string) bool {
	for _, executable := range []string{
		filepath.Join("app", "utautts-gui.exe"),
		"utautts.exe",
		"utautts",
	} {
		if info, err := os.Stat(filepath.Join(dir, executable)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func preservePath(target, stage, rel string) error {
	clean, err := safePreservePath(rel)
	if err != nil {
		return err
	}
	if filepath.ToSlash(clean) == "models" {
		return mergeUserModels(target, stage)
	}
	source := filepath.Join(target, clean)
	destination := filepath.Join(stage, clean)
	if _, err := os.Lstat(source); err != nil {
		if os.IsNotExist(err) {
			logf("preserve path is absent; skipping: %s", source)
			return nil
		}
		return fmt.Errorf("inspect source %s: %w", source, err)
	}
	return linkTree(source, destination)
}

// mergeUserModelsは、新しいパッケージのモデルを保ったまま、旧インストールに
// だけあった管理外のモデルファイルを引き継ぐ。同名の同梱モデルは新しい内容で更新する。
func mergeUserModels(target, stage string) error {
	source := filepath.Join(target, "models")
	if _, err := os.Lstat(source); err != nil {
		if os.IsNotExist(err) {
			logf("preserve path is absent; skipping: %s", source)
			return nil
		}
		return fmt.Errorf("inspect source %s: %w", source, err)
	}
	destination := filepath.Join(stage, "models")
	return filepath.WalkDir(source, func(sourcePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, sourcePath)
		if err != nil {
			return err
		}
		if relative == "." {
			if info, err := os.Lstat(destination); err == nil && !info.IsDir() {
				return fmt.Errorf("cannot preserve user models: %s is not a directory", destination)
			}
			return os.MkdirAll(destination, 0o755)
		}
		destinationPath := filepath.Join(destination, relative)
		if entry.IsDir() {
			if info, err := os.Lstat(destinationPath); err == nil && !info.IsDir() {
				return filepath.SkipDir
			} else if err != nil && !os.IsNotExist(err) {
				return err
			}
			return os.MkdirAll(destinationPath, 0o755)
		}
		if _, err := os.Lstat(destinationPath); err == nil {
			// 同梱モデルは新しいパッケージ側を優先する。
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			targetPath, err := os.Readlink(sourcePath)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(targetPath, destinationPath); err == nil {
				return nil
			}
		}
		if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
			return err
		}
		if err := os.Link(sourcePath, destinationPath); err == nil {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return copyFile(sourcePath, destinationPath, info.Mode().Perm())
	})
}

func linkTree(source, destination string) error {
	return filepath.WalkDir(source, func(sourcePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, sourcePath)
		if err != nil {
			return err
		}
		destinationPath := filepath.Join(destination, relative)
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(sourcePath)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
				return err
			}
			if err := removeExistingEntry(destinationPath); err != nil {
				return err
			}
			if err := os.Symlink(target, destinationPath); err == nil {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return copyFile(sourcePath, destinationPath, info.Mode().Perm())
		}
		if entry.IsDir() {
			if info, err := os.Lstat(destinationPath); err == nil && !info.IsDir() {
				if err := os.Remove(destinationPath); err != nil {
					return err
				}
			}
			return os.MkdirAll(destinationPath, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
			return err
		}
		if err := removeExistingEntry(destinationPath); err != nil {
			return err
		}
		if err := os.Link(sourcePath, destinationPath); err == nil {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return copyFile(sourcePath, destinationPath, info.Mode().Perm())
	})
}

func safePreservePath(value string) (string, error) {
	normalized := strings.ReplaceAll(value, `\`, "/")
	hasWindowsVolume := len(normalized) >= 2 &&
		((normalized[0] >= 'a' && normalized[0] <= 'z') || (normalized[0] >= 'A' && normalized[0] <= 'Z')) &&
		normalized[1] == ':'
	if value == "" || strings.ContainsRune(value, 0) || path.IsAbs(normalized) ||
		filepath.IsAbs(value) || filepath.VolumeName(value) != "" || hasWindowsVolume {
		return "", fmt.Errorf("preserve path must be a relative path: %q", value)
	}
	clean := path.Clean(normalized)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("preserve path escapes the package root: %q", value)
	}
	return filepath.FromSlash(clean), nil
}

func copyFile(source, destination string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	if err != nil {
		return err
	}
	return os.Chmod(destination, mode)
}

func sanitizeToken(value string) string {
	if value == "" {
		return "latest"
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, value)
}

func launchApp(target string) {
	if runtime.GOOS == "darwin" {
		app := filepath.Join(target, "UtauTTS.app")
		launcher := filepath.Join(app, "Contents", "MacOS", "utautts")
		if info, err := os.Stat(launcher); err == nil && !info.IsDir() {
			command := exec.Command(launcher)
			command.Dir = target
			command.Env = append(os.Environ(), "UTAUTTS_UPDATE_RELAUNCH=1")
			if err := command.Start(); err != nil {
				logf("relaunch failed: %v", err)
				return
			}
			logf("relaunched %s", app)
			return
		}
	}
	var launcher string
	for _, relative := range []string{"utautts.exe", filepath.Join("app", "utautts-gui.exe"), "utautts"} {
		candidate := filepath.Join(target, relative)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			launcher = candidate
			break
		}
	}
	if launcher == "" {
		logf("cannot relaunch: no GUI executable found under %s", target)
		return
	}
	command := exec.Command(launcher)
	command.Dir = target
	command.Env = append(os.Environ(), "UTAUTTS_UPDATE_RELAUNCH=1")
	if err := command.Start(); err != nil {
		logf("relaunch failed: %v", err)
		return
	}
	logf("relaunched %s", launcher)
}
