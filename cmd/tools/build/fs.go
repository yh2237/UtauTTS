package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if fileExists(filepath.Join(dir, "go.mod")) && dirExists(filepath.Join(dir, "qt")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not locate UtauTTS repository root from working directory")
		}
		dir = parent
	}
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func dirExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func ensureUnder(base, target string) error {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return err
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("path %s must be a subdirectory of %s", absTarget, absBase)
	}
	return nil
}

func resetDirUnder(base, target string) error {
	if err := ensureUnder(base, target); err != nil {
		return err
	}
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	return os.MkdirAll(target, 0o755)
}

func runCmd(dir string, env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if env != nil {
		cmd.Env = env
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func runCmdOutput(dir string, env []string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, string(out))
	}
	return strings.TrimSpace(string(out)), nil
}

func withEnv(overrides map[string]string) []string {
	env := os.Environ()
	result := make([]string, 0, len(env)+len(overrides))
	seen := make(map[string]bool, len(overrides))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if !ok {
			result = append(result, entry)
			continue
		}
		matched := false
		for k, v := range overrides {
			if strings.EqualFold(key, k) {
				if !seen[k] {
					result = append(result, k+"="+v)
					seen[k] = true
				}
				matched = true
				break
			}
		}
		if !matched {
			result = append(result, entry)
		}
	}
	for k, v := range overrides {
		if !seen[k] {
			result = append(result, k+"="+v)
		}
	}
	return result
}

func prependPath(dirs ...string) string {
	sep := string(os.PathListSeparator)
	var parts []string
	for _, d := range dirs {
		if d != "" && dirExists(d) {
			parts = append(parts, d)
		}
	}
	if cur := os.Getenv("PATH"); cur != "" {
		parts = append(parts, cur)
	}
	return strings.Join(parts, sep)
}

func resolveTool(configured, bundled, commandName string) (string, error) {
	if configured != "" {
		if fileExists(configured) {
			return filepath.Abs(configured)
		}
		if found, err := exec.LookPath(configured); err == nil {
			return found, nil
		}
		return "", fmt.Errorf("configured %s was not found: %s", commandName, configured)
	}
	if bundled != "" && fileExists(bundled) {
		return filepath.Abs(bundled)
	}
	if found, err := exec.LookPath(commandName); err == nil {
		return found, nil
	}
	return "", fmt.Errorf("%s was not found in PATH", commandName)
}

func downloadFile(url, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	tmp := destination + ".download"
	client := &http.Client{Timeout: 30 * time.Minute}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		fmt.Printf("Downloading %s\n", url)
		if err := downloadOnce(client, url, tmp); err != nil {
			lastErr = err
			_ = os.Remove(tmp)
			continue
		}
		return os.Rename(tmp, destination)
	}
	return fmt.Errorf("download failed for %s: %w", url, lastErr)
}

func downloadVerified(url, destination, expectedSHA256 string) error {
	expected := strings.ToLower(strings.TrimSpace(expectedSHA256))
	if fileExists(destination) {
		if got, err := fileSHA256(destination); err == nil && got == expected {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	tmp := destination + ".download"
	client := &http.Client{Timeout: 30 * time.Minute}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if attempt > 1 {
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
		}
		fmt.Printf("Downloading %s\n", url)
		if err := downloadOnce(client, url, tmp); err != nil {
			lastErr = err
			_ = os.Remove(tmp)
			continue
		}
		got, err := fileSHA256(tmp)
		if err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if got != expected {
			_ = os.Remove(tmp)
			return fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", filepath.Base(destination), expected, got)
		}
		return os.Rename(tmp, destination)
	}
	return fmt.Errorf("download failed for %s: %w", url, lastErr)
}

func downloadOnce(client *http.Client, url, tmp string) error {
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			return os.Symlink(link, target)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
}

func extractTarGz(archivePath, dstDir string, stripComponents int, onlyFiles []string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	allow := map[string]bool{}
	for _, name := range onlyFiles {
		allow[path.Clean(name)] = true
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		clean := path.Clean(strings.ReplaceAll(hdr.Name, "\\", "/"))
		if len(allow) > 0 && !allow[clean] {
			continue
		}
		parts := strings.Split(clean, "/")
		if len(parts) <= stripComponents {
			continue
		}
		rel := path.Clean(strings.Join(parts[stripComponents:], "/"))
		if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
			return fmt.Errorf("unsafe tar path: %s", hdr.Name)
		}
		target := filepath.Join(dstDir, filepath.FromSlash(rel))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}

func decodeCP932ZipName(f *zip.File) string {
	if f.Flags&0x800 != 0 {
		return f.Name
	}
	name, _, err := transform.String(japanese.ShiftJIS.NewDecoder(), f.Name)
	if err != nil || strings.ContainsRune(name, '\ufffd') {
		return f.Name
	}
	return name
}

func extractCP932Zip(archivePath, dstDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		name := strings.ReplaceAll(decodeCP932ZipName(f), "\\", "/")
		clean := path.Clean(name)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.Contains(clean, ":") {
			return fmt.Errorf("unsafe zip path: %s", name)
		}
		target := filepath.Join(dstDir, filepath.FromSlash(clean))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			src.Close()
			return err
		}
		if _, err := io.Copy(out, src); err != nil {
			out.Close()
			src.Close()
			return err
		}
		src.Close()
		if err := out.Close(); err != nil {
			return err
		}
	}
	return nil
}

func findSevenZip() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if base == "" {
			continue
		}
		candidate := filepath.Join(base, "7-Zip", "7z.exe")
		if fileExists(candidate) {
			return candidate
		}
	}
	return ""
}

func createZip(srcDir, dstZip string) error {
	_ = os.Remove(dstZip)
	if err := os.MkdirAll(filepath.Dir(dstZip), 0o755); err != nil {
		return err
	}
	// macOS bundles contain symlinks inside .app/Contents/Frameworks; use zip -qyr when present.
	if runtime.GOOS == "darwin" {
		if zipBin, err := exec.LookPath("zip"); err == nil {
			return runCmd(srcDir, nil, zipBin, "-qyr", dstZip, ".")
		}
	}
	// 7-Zip on Windows compresses multi-threaded with UTF-8 headers (-mcu=on).
	if sevenZip := findSevenZip(); sevenZip != "" {
		cmd := exec.Command(sevenZip, "a", "-tzip", "-mx=3", "-mmt=on", "-mcu=on", "-y", "-bso0", "-bsp0", dstZip, "*")
		cmd.Dir = srcDir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := cmd.Run()
		if err == nil {
			return nil
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil
		}
		return fmt.Errorf("7-Zip failed for %s: %w", dstZip, err)
	}
	return createZipGo(srcDir, dstZip)
}

func createZipGo(srcDir, dstZip string) error {
	out, err := os.Create(dstZip)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	err = filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == srcDir {
			return nil
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(p)
			if err != nil {
				return err
			}
			hdr, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			hdr.Name = relSlash
			hdr.Method = zip.Store
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			_, err = io.WriteString(w, linkTarget)
			return err
		}
		if info.IsDir() {
			hdr, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			hdr.Name = relSlash + "/"
			_, err = zw.CreateHeader(hdr)
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = relSlash
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(w, in)
		return err
	})
	closeErr := zw.Close()
	fileErr := out.Close()
	if err != nil {
		_ = os.Remove(dstZip)
		return err
	}
	if closeErr != nil {
		_ = os.Remove(dstZip)
		return closeErr
	}
	return fileErr
}
