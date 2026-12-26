package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func resolvePython(root, configured string) (string, error) {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	if envPy := os.Getenv("PYTHON"); envPy != "" {
		candidates = append(candidates, envPy)
	}
	if runtime.GOOS == "windows" {
		candidates = append(candidates, filepath.Join(root, ".venv", "Scripts", "python.exe"), "python", "python3")
	} else {
		candidates = append(candidates, filepath.Join(root, ".venv", "bin", "python"), "python3", "python")
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if fileExists(c) {
			return filepath.Abs(c)
		}
		if p, err := exec.LookPath(c); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("python was not found in PATH (set PYTHON to override)")
}

func ensureOpenJTalkDictionary(cacheDir, dstParentDir string) (string, error) {
	dictDir := filepath.Join(dstParentDir, openJTalkDictName)
	if fileExists(filepath.Join(dictDir, "sys.dic")) {
		return dictDir, nil
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	archive := filepath.Join(cacheDir, openJTalkDictName+".tar.gz")
	if err := downloadVerified(openJTalkDictURL, archive, openJTalkDictSHA256); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dstParentDir, 0o755); err != nil {
		return "", err
	}
	if err := extractTarGz(archive, dstParentDir); err != nil {
		return "", fmt.Errorf("extracting Open JTalk dictionary: %w", err)
	}
	if !fileExists(filepath.Join(dictDir, "sys.dic")) {
		return "", fmt.Errorf("extracted Open JTalk dictionary is missing sys.dic at %s", dictDir)
	}
	return dictDir, nil
}

func cmdDict(root string, args []string) error {
	fs := flag.NewFlagSet("dict", flag.ContinueOnError)
	outDir := filepath.Join(root, "runtime")
	cacheDir := filepath.Join(root, "build", "cache")
	fs.StringVar(&outDir, "out", outDir, "directory where open_jtalk_dic_utf_8-1.11 will be placed")
	fs.StringVar(&cacheDir, "cache", cacheDir, "download cache directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dictDir, err := ensureOpenJTalkDictionary(cacheDir, outDir)
	if err != nil {
		return err
	}
	fmt.Printf("Open JTalk dictionary ready: %s\n", dictDir)
	return nil
}
