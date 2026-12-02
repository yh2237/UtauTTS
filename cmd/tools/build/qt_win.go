package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

type qtWinOptions struct {
	QtRoot      string
	OutDir      string
	MSYS2Root   string
	QtMinGWRoot string
	QtToolsRoot string
	CMake       string
	Ninja       string
}

func pruneWindowsQtDeploy(appDir string) error {
	_ = os.RemoveAll(filepath.Join(appDir, "translations"))
	_ = os.RemoveAll(filepath.Join(appDir, "qmltooling"))

	controlsDir := filepath.Join(appDir, "qml", "QtQuick", "Controls")
	for _, style := range qtUnusedControlStyles {
		_ = os.RemoveAll(filepath.Join(controlsDir, style))
	}
	dialogDir := filepath.Join(appDir, "qml", "QtQuick", "Dialogs", "quickimpl", "qml")
	for _, style := range qtUnusedDialogStyles {
		_ = os.RemoveAll(filepath.Join(dialogDir, style))
	}
	for _, dll := range qtUnusedWinStyleDLLs {
		_ = os.Remove(filepath.Join(appDir, dll))
	}

	return filepath.WalkDir(appDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if isPrunedQtFile(d.Name()) {
			return os.Remove(p)
		}
		return nil
	})
}

func buildQtWin(root string, opts qtWinOptions) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("Windows Qt build must run on Windows")
	}
	standaloneDev := strings.TrimSpace(opts.OutDir) == ""
	if standaloneDev {
		opts.OutDir = filepath.Join(root, "build", "qt-package")
	}
	outDir, err := filepath.Abs(opts.OutDir)
	if err != nil {
		return err
	}
	appDir := filepath.Join(outDir, "app")
	nativeDir := filepath.Join(root, "build", "native")
	qtBuildDir := filepath.Join(root, "build", "qt")

	tc, err := resolveWindowsToolchain(root, opts.QtRoot, opts.QtToolsRoot, opts.QtMinGWRoot, opts.CMake, opts.Ninja, true)
	if err != nil {
		return err
	}
	deployTool := filepath.Join(tc.QtRoot, "bin", "windeployqt.exe")
	if !fileExists(deployTool) {
		return fmt.Errorf("windeployqt.exe was not found under %s", tc.QtRoot)
	}

	msys2Root := opts.MSYS2Root
	if msys2Root == "" {
		msys2Root = os.Getenv("MSYS2_ROOT")
	}
	if msys2Root == "" {
		msys2Root = `C:\msys64`
	}
	msys2Root, err = filepath.Abs(msys2Root)
	if err != nil {
		return err
	}

	cc := filepath.Join(tc.MinGWBin, "gcc.exe")
	cxx := filepath.Join(tc.MinGWBin, "g++.exe")
	windres := filepath.Join(tc.MinGWBin, "windres.exe")
	gendef := filepath.Join(tc.MinGWBin, "gendef.exe")
	dlltool := filepath.Join(tc.MinGWBin, "dlltool.exe")
	goCC := filepath.Join(msys2Root, "mingw64", "bin", "clang.exe")
	goCXX := filepath.Join(msys2Root, "mingw64", "bin", "clang++.exe")
	for _, required := range []string{cc, cxx, windres, gendef, dlltool, goCC, goCXX, tc.CMake, tc.Ninja} {
		if !fileExists(required) {
			return fmt.Errorf("required Windows Qt build tool was not found: %s", required)
		}
	}

	for _, dir := range []string{nativeDir, qtBuildDir, outDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(appDir); err != nil {
		return err
	}
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return err
	}

	cgoEnv := withEnv(map[string]string{
		"CGO_ENABLED": "1",
		"CC":          goCC,
		"CXX":         goCXX,
		"GOCACHE":     filepath.Join(root, "build", "go-cache-qt-cgo"),
		"PATH":        prependPath(filepath.Dir(goCC)),
	})
	dllPath := filepath.Join(nativeDir, "utautts_native.dll")
	if err := runCmd(root, cgoEnv, "go", "build", "-trimpath", "-buildmode=c-shared",
		"-ldflags", "-s -w", "-o", dllPath, "./cmd/utautts-native"); err != nil {
		return fmt.Errorf("Go native library build failed: %w", err)
	}
	if err := runCmd(nativeDir, cgoEnv, gendef, "utautts_native.dll"); err != nil {
		return fmt.Errorf("gendef failed: %w", err)
	}
	defBytes, err := os.ReadFile(filepath.Join(nativeDir, "utautts_native.def"))
	if err != nil {
		return err
	}
	defText := string(defBytes)
	var missing []string
	for _, sym := range []string{"UtauTTSCreate", "UtauTTSLastError", "UtauTTSCall", "UtauTTSDestroy", "UtauTTSFree"} {
		re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sym) + `\s*$`)
		if !re.MatchString(defText) {
			missing = append(missing, sym)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("Go native DLL is missing C exports: %s", strings.Join(missing, ", "))
	}
	if err := runCmd(nativeDir, cgoEnv, dlltool, "-d", "utautts_native.def", "-l", "utautts_native.dll.a", "-D", "utautts_native.dll"); err != nil {
		return fmt.Errorf("dlltool failed: %w", err)
	}

	qtEnv := withEnv(map[string]string{
		"PATH": prependPath(filepath.Dir(tc.Ninja), tc.MinGWBin),
	})
	if err := runCmd(root, qtEnv, tc.CMake,
		"-S", filepath.Join(root, "qt"),
		"-B", qtBuildDir,
		"-G", "Ninja",
		"-DCMAKE_PREFIX_PATH="+tc.QtRoot,
		"-DUTAUTTS_NATIVE_DIR="+nativeDir,
		"-DCMAKE_C_COMPILER="+cc,
		"-DCMAKE_CXX_COMPILER="+cxx,
		"-DCMAKE_BUILD_TYPE=Release"); err != nil {
		return fmt.Errorf("Qt CMake configure failed: %w", err)
	}
	if err := runCmd(root, qtEnv, tc.CMake, "--build", qtBuildDir, "--config", "Release"); err != nil {
		return fmt.Errorf("Qt build failed: %w", err)
	}

	var qtExe string
	_ = filepath.WalkDir(qtBuildDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.EqualFold(d.Name(), "utautts.exe") && qtExe == "" {
			qtExe = p
		}
		return nil
	})
	if qtExe == "" {
		return fmt.Errorf("utautts.exe was not produced under %s", qtBuildDir)
	}
	guiExe := filepath.Join(appDir, "utautts-gui.exe")
	if err := copyFile(qtExe, guiExe); err != nil {
		return err
	}
	if err := copyFile(dllPath, filepath.Join(appDir, "utautts_native.dll")); err != nil {
		return err
	}

	if err := runCmd(root, qtEnv, deployTool,
		"--release",
		"--qmldir", filepath.Join(root, "qt", "qml"),
		"--no-system-d3d-compiler",
		"--no-system-dxc-compiler",
		"--no-opengl-sw",
		"--no-ffmpeg",
		"--no-translations",
		guiExe); err != nil {
		return fmt.Errorf("windeployqt failed: %w", err)
	}
	if err := pruneWindowsQtDeploy(appDir); err != nil {
		return err
	}

	launcherDir := filepath.Join(root, "cmd", "utautts-launcher")
	launcherIcon := filepath.Join(launcherDir, "utautts.ico")
	launcherSyso := filepath.Join(launcherDir, "utautts.syso")
	if err := copyFile(filepath.Join(root, "icons", "utautts.ico"), launcherIcon); err != nil {
		return err
	}
	defer func() {
		_ = os.Remove(launcherIcon)
		_ = os.Remove(launcherSyso)
	}()
	if err := runCmd(launcherDir, qtEnv, windres, "utautts.rc", "--output-format=coff", "--target=pe-x86-64", "--output=utautts.syso"); err != nil {
		return fmt.Errorf("Windows launcher icon resource generation failed: %w", err)
	}

	toolsDir := filepath.Join(outDir, "tools")
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		return err
	}
	launcherEnv := withEnv(map[string]string{
		"GOCACHE": filepath.Join(root, "build", "go-cache"),
	})
	if err := runCmd(root, launcherEnv, "go", "build", "-trimpath", "-ldflags", "-H windowsgui -s -w",
		"-o", filepath.Join(outDir, "utautts.exe"), "./cmd/utautts-launcher"); err != nil {
		return fmt.Errorf("Qt launcher build failed: %w", err)
	}
	if err := runCmd(root, launcherEnv, "go", "build", "-trimpath", "-ldflags", "-H windowsgui -s -w",
		"-o", filepath.Join(toolsDir, "utautts-updater.exe"), "./cmd/utautts-updater"); err != nil {
		return fmt.Errorf("Qt updater build failed: %w", err)
	}

	for _, stale := range []string{"generic", "iconengines", "imageformats", "multimedia", "networkinformation", "platforms", "qml", "qmltooling", "tls", "translations"} {
		_ = os.RemoveAll(filepath.Join(outDir, stale))
	}
	if rootDLLs, err := filepath.Glob(filepath.Join(outDir, "*.dll")); err == nil {
		for _, p := range rootDLLs {
			_ = os.Remove(p)
		}
	}

	if standaloneDev {
		for _, name := range []string{"models", "runtime", "voice"} {
			_ = os.RemoveAll(filepath.Join(outDir, name))
		}
		if err := copyDir(filepath.Join(root, "models"), filepath.Join(outDir, "models")); err != nil {
			return err
		}
		var runtimeSrc string
		for _, candidate := range []string{filepath.Join(root, "runtime"), filepath.Join(root, "release", "UtauTTS", "runtime")} {
			if fileExists(filepath.Join(candidate, "utautts-openjtalk-engine.dll")) {
				runtimeSrc = candidate
				break
			}
		}
		if runtimeSrc != "" {
			if err := copyDir(runtimeSrc, filepath.Join(outDir, "runtime")); err != nil {
				return err
			}
		} else {
			fmt.Fprintln(os.Stderr, "warning: runtime assets were not found; run `go run ./cmd/tools/build native` to prepare Open JTalk and WORLD assets")
		}
		voiceDir := filepath.Join(outDir, "voice")
		if err := os.MkdirAll(voiceDir, 0o755); err != nil {
			return err
		}
		archives, _ := filepath.Glob(filepath.Join(root, "voice", "*.zip"))
		sort.Strings(archives)
		for _, archive := range archives {
			if err := extractCP932Zip(archive, voiceDir); err != nil {
				return err
			}
		}
	}

	fmt.Printf("Built Qt package at %s\n", outDir)
	return nil
}

func cmdQtWin(root string, args []string) error {
	fs := flag.NewFlagSet("qt", flag.ContinueOnError)
	var opts qtWinOptions
	fs.StringVar(&opts.QtRoot, "qt-root", "", "Qt MinGW kit directory")
	fs.StringVar(&opts.OutDir, "out", "", "output directory (empty = build/qt-package dev layout)")
	fs.StringVar(&opts.MSYS2Root, "msys2", "", "MSYS2 root directory")
	fs.StringVar(&opts.QtMinGWRoot, "qt-mingw", "", "Qt MinGW compiler directory")
	fs.StringVar(&opts.QtToolsRoot, "qt-tools", "", "Qt Tools directory")
	fs.StringVar(&opts.CMake, "cmake", "", "cmake executable")
	fs.StringVar(&opts.Ninja, "ninja", "", "ninja executable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return buildQtWin(root, opts)
}
