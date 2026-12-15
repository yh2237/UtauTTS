package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
	if err := extractTarGz(archive, dstParentDir, 0, nil); err != nil {
		return "", fmt.Errorf("extracting Open JTalk dictionary: %w", err)
	}
	if !fileExists(filepath.Join(dictDir, "sys.dic")) {
		return "", fmt.Errorf("extracted Open JTalk dictionary is missing sys.dic at %s", dictDir)
	}
	return dictDir, nil
}

func ensureUniG2PModel(cacheDir, dstParentDir string) (string, error) {
	modelDir := filepath.Join(dstParentDir, unig2pModelName)
	cacheModelDir := filepath.Join(cacheDir, unig2pModelName)
	for _, asset := range unig2pModelAssets {
		dst := filepath.Join(modelDir, asset.Name)
		if got, err := fileSHA256(dst); err == nil && got == asset.SHA256 {
			continue
		}
		cached := filepath.Join(cacheModelDir, asset.Name)
		if err := downloadVerified(asset.URL, cached, asset.SHA256); err != nil {
			return "", err
		}
		if err := copyFile(cached, dst); err != nil {
			return "", err
		}
	}
	return modelDir, nil
}

func cmdUniG2P(root string, args []string) error {
	fs := flag.NewFlagSet("unig2p", flag.ContinueOnError)
	outDir := filepath.Join(root, "runtime")
	cacheDir := filepath.Join(root, "build", "cache")
	fs.StringVar(&outDir, "out", outDir, "directory where unig2p-v0.1.0 will be placed")
	fs.StringVar(&cacheDir, "cache", cacheDir, "download cache directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	modelDir, err := ensureUniG2PModel(cacheDir, outDir)
	if err != nil {
		return err
	}
	fmt.Printf("UniG2P model ready: %s\n", modelDir)
	return nil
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

func cmdModels(root string, args []string) error {
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	defaultDst := filepath.Join(root, "models", "reference")
	dst := defaultDst
	pythonCmd := ""
	fs.StringVar(&dst, "out", dst, "destination directory for reference models")
	fs.StringVar(&pythonCmd, "python", "", "python executable for WavLM safetensors conversion")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		dst = fs.Arg(0)
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	absDefault, _ := filepath.Abs(defaultDst)

	legacyDir := filepath.Join(root, "models", "english-reference")
	if strings.EqualFold(absDst, absDefault) && dirExists(legacyDir) && !fileExists(filepath.Join(absDst, "kokoro-v1_0.pth")) {
		if err := copyDir(legacyDir, absDst); err != nil {
			return fmt.Errorf("migrating legacy reference models: %w", err)
		}
		_ = os.RemoveAll(legacyDir)
	}

	if err := os.MkdirAll(absDst, 0o755); err != nil {
		return err
	}
	for _, asset := range referenceModelAssets {
		target := filepath.Join(absDst, filepath.FromSlash(asset.Name))
		if err := downloadVerified(asset.URL, target, asset.SHA256); err != nil {
			return err
		}
	}

	wavlmConfigTarget := filepath.Join(absDst, filepath.FromSlash(wavlmConfigAsset.Name))
	if err := downloadVerified(wavlmConfigAsset.URL, wavlmConfigTarget, wavlmConfigAsset.SHA256); err != nil {
		return err
	}
	safetensorsPath := filepath.Join(absDst, "wavlm", "wavlm-base-plus.safetensors")
	if !fileExists(safetensorsPath) {
		binPath := filepath.Join(absDst, filepath.FromSlash(wavlmWeightsAsset.Name))
		if err := downloadVerified(wavlmWeightsAsset.URL, binPath, wavlmWeightsAsset.SHA256); err != nil {
			return err
		}
		py, err := resolvePython(root, pythonCmd)
		if err != nil {
			return fmt.Errorf("WavLM conversion requires Python with torch, numpy, and safetensors: %w", err)
		}
		fmt.Printf("Converting %s to safetensors\n", binPath)
		script := "import sys, torch; from safetensors.torch import save_file; " +
			"state = torch.load(sys.argv[1], map_location='cpu', weights_only=True); " +
			"save_file({k: v.contiguous() for k, v in state.items()}, sys.argv[2])"
		if err := runCmd(root, nil, py, "-c", script, binPath, safetensorsPath); err != nil {
			return fmt.Errorf("WavLM conversion failed (Python with torch, numpy, and safetensors is required): %w", err)
		}
	}
	if removed, err := pruneSafetensors(safetensorsPath, unusedWavLMTensor); err != nil {
		return fmt.Errorf("pruning WavLM layers: %w", err)
	} else if removed > 0 {
		fmt.Printf("Removed %d tensors of WavLM layers after layer %d\n", removed, wavlmUsedLayers)
	}

	fmt.Printf("Reference models ready: %s\n", absDst)
	return nil
}
