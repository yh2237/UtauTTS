package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/yh2237/UtauTTS/cmd/tools/internal/toolutil"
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

func fileExists(p string) bool { return toolutil.FileExists(p) }
func dirExists(p string) bool  { return toolutil.DirExists(p) }

func fileSHA256(p string) (string, error) { return toolutil.FileSHA256(p) }

func ensureUnder(base, target string) error { return toolutil.EnsureUnder(base, target) }

func resetDirUnder(base, target string) error { return toolutil.ResetDirUnder(base, target) }

func runCmd(dir string, env []string, name string, args ...string) error {
	return toolutil.Run(dir, env, name, args...)
}

func runCmdOutput(dir string, env []string, name string, args ...string) (string, error) {
	return toolutil.RunOutput(dir, env, name, args...)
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
	return toolutil.DownloadFile(url, destination)
}

func downloadVerified(url, destination, expectedSHA256 string) error {
	return toolutil.DownloadVerified(url, destination, expectedSHA256)
}

func copyFile(src, dst string) error { return toolutil.CopyFile(src, dst) }

func copyDir(src, dst string) error { return toolutil.CopyDir(src, dst) }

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
		case tar.TypeReg:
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

func decodeCP932ZipName(f *zip.File) string { return toolutil.DecodeZipName(f) }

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
