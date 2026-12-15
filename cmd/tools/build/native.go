package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type qtWinToolchain struct {
	QtRoot    string
	ToolsRoot string
	MinGWRoot string
	MinGWBin  string
	CMake     string
	Ninja     string
}

func compareNumericVersions(a, b string) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) > n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(ap) {
			ai, _ = strconv.Atoi(ap[i])
		}
		if i < len(bp) {
			bi, _ = strconv.Atoi(bp[i])
		}
		if ai != bi {
			if ai < bi {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}

func findVersionedKit(baseDir, subDir, markerRel string) string {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return ""
	}
	var versions []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		candidate := filepath.Join(baseDir, e.Name(), subDir)
		if fileExists(filepath.Join(candidate, filepath.FromSlash(markerRel))) {
			versions = append(versions, e.Name())
		}
	}
	if len(versions) == 0 {
		return ""
	}
	sort.Slice(versions, func(i, j int) bool {
		return compareNumericVersions(versions[i], versions[j]) > 0
	})
	return filepath.Join(baseDir, versions[0], subDir)
}

func resolveWindowsQtRoot(root, configured string) (string, error) {
	if configured == "" {
		configured = os.Getenv("QT_ROOT")
	}
	if configured == "" {
		configured = findVersionedKit(filepath.Join(root, ".qt"), "mingw_64", "lib/cmake/Qt6/Qt6Config.cmake")
	}
	if configured == "" {
		return "", fmt.Errorf("Qt 6.5+ SDK was not found; set QT_ROOT (e.g. C:\\Qt\\6.8.3\\mingw_64) or install under .qt/<version>/mingw_64")
	}
	abs, err := filepath.Abs(configured)
	if err != nil {
		return "", err
	}
	if !fileExists(filepath.Join(abs, "lib", "cmake", "Qt6", "Qt6Config.cmake")) {
		return "", fmt.Errorf("Qt6Config.cmake was not found under %s", abs)
	}
	return abs, nil
}

func resolveWindowsToolsRoot(root, qtRoot, configured string) string {
	if configured != "" {
		abs, _ := filepath.Abs(configured)
		return abs
	}
	if env := os.Getenv("QT_TOOLS_ROOT"); env != "" {
		abs, _ := filepath.Abs(env)
		return abs
	}
	if qtRoot != "" {
		candidate := filepath.Clean(filepath.Join(qtRoot, "..", "..", "Tools"))
		if dirExists(candidate) {
			return candidate
		}
	}
	return filepath.Join(root, ".qt", "Tools")
}

func resolveWindowsMinGW(toolsRoot, configured string) (string, error) {
	if configured == "" {
		configured = os.Getenv("QT_MINGW_ROOT")
	}
	if configured == "" {
		preferred := filepath.Join(toolsRoot, "mingw1310_64")
		if fileExists(filepath.Join(preferred, "bin", "g++.exe")) {
			configured = preferred
		} else if entries, err := os.ReadDir(toolsRoot); err == nil {
			var names []string
			for _, e := range entries {
				if e.IsDir() && fileExists(filepath.Join(toolsRoot, e.Name(), "bin", "g++.exe")) {
					names = append(names, e.Name())
				}
			}
			sort.Sort(sort.Reverse(sort.StringSlice(names)))
			if len(names) > 0 {
				configured = filepath.Join(toolsRoot, names[0])
			}
		}
	}
	if configured == "" {
		return "", fmt.Errorf("Qt MinGW compiler was not found below %s (set QT_MINGW_ROOT)", toolsRoot)
	}
	abs, err := filepath.Abs(configured)
	if err != nil {
		return "", err
	}
	if !fileExists(filepath.Join(abs, "bin", "g++.exe")) {
		return "", fmt.Errorf("g++.exe was not found under %s", abs)
	}
	return abs, nil
}

func resolveWindowsToolchain(root, qtRoot, qtToolsRoot, qtMinGWRoot, cmakeCmd, ninjaCmd string, requireQt bool) (qtWinToolchain, error) {
	var tc qtWinToolchain
	if requireQt || qtRoot != "" || os.Getenv("QT_ROOT") != "" {
		var err error
		tc.QtRoot, err = resolveWindowsQtRoot(root, qtRoot)
		if err != nil && requireQt {
			return tc, err
		}
	}
	tc.ToolsRoot = resolveWindowsToolsRoot(root, tc.QtRoot, qtToolsRoot)
	var err error
	tc.MinGWRoot, err = resolveWindowsMinGW(tc.ToolsRoot, qtMinGWRoot)
	if err != nil {
		return tc, err
	}
	tc.MinGWBin = filepath.Join(tc.MinGWRoot, "bin")
	if cmakeCmd == "" {
		cmakeCmd = os.Getenv("CMAKE")
	}
	if ninjaCmd == "" {
		ninjaCmd = os.Getenv("NINJA")
	}
	tc.CMake, err = resolveTool(cmakeCmd, filepath.Join(tc.ToolsRoot, "CMake_64", "bin", "cmake.exe"), "cmake")
	if err != nil {
		return tc, err
	}
	tc.Ninja, err = resolveTool(ninjaCmd, filepath.Join(tc.ToolsRoot, "Ninja", "ninja.exe"), "ninja")
	if err != nil {
		return tc, err
	}
	return tc, nil
}

type nativeOptions struct {
	OutDir      string
	QtToolsRoot string
	QtMinGWRoot string
	CMake       string
	Ninja       string
}

func buildNativeEngines(root string, opts nativeOptions) error {
	if opts.OutDir == "" {
		opts.OutDir = filepath.Join(root, "runtime")
	}
	outDir, err := filepath.Abs(opts.OutDir)
	if err != nil {
		return err
	}

	var cmakeBin, ninjaBin, buildDir, ext string
	var cmakeArgs []string
	var env []string

	switch runtime.GOOS {
	case "windows":
		tc, err := resolveWindowsToolchain(root, "", opts.QtToolsRoot, opts.QtMinGWRoot, opts.CMake, opts.Ninja, false)
		if err != nil {
			return err
		}
		cmakeBin = tc.CMake
		ninjaBin = tc.Ninja
		buildDir = filepath.Join(root, "build", "native-windows")
		ext = "dll"
		env = withEnv(map[string]string{"PATH": prependPath(tc.MinGWBin, filepath.Dir(ninjaBin))})
		cmakeArgs = []string{
			"-S", filepath.Join(root, "native"),
			"-B", buildDir,
			"-G", "Ninja",
			"-DCMAKE_BUILD_TYPE=Release",
			"-DCMAKE_MAKE_PROGRAM=" + ninjaBin,
			"-DCMAKE_C_COMPILER=" + filepath.Join(tc.MinGWBin, "gcc.exe"),
			"-DCMAKE_CXX_COMPILER=" + filepath.Join(tc.MinGWBin, "g++.exe"),
		}
	case "darwin":
		ext = "dylib"
		buildDir = filepath.Join(root, "build", "native-darwin")
	default:
		ext = "so"
		buildDir = filepath.Join(root, "build", "native-linux")
	}

	if runtime.GOOS != "windows" {
		cmakeReq := opts.CMake
		if cmakeReq == "" {
			cmakeReq = os.Getenv("CMAKE")
		}
		ninjaReq := opts.Ninja
		if ninjaReq == "" {
			ninjaReq = os.Getenv("NINJA")
		}
		cmakeBin, err = resolveTool(cmakeReq, "", "cmake")
		if err != nil {
			return err
		}
		ninjaBin, err = resolveTool(ninjaReq, "", "ninja")
		if err != nil {
			return err
		}
		cmakeArgs = []string{
			"-S", filepath.Join(root, "native"),
			"-B", buildDir,
			"-G", "Ninja",
			"-DCMAKE_BUILD_TYPE=Release",
			"-DCMAKE_MAKE_PROGRAM=" + ninjaBin,
		}
	}

	if err := runCmd(root, env, cmakeBin, cmakeArgs...); err != nil {
		return fmt.Errorf("native engine configure failed: %w", err)
	}
	if err := runCmd(root, env, cmakeBin, "--build", buildDir, "--config", "Release"); err != nil {
		return fmt.Errorf("native engine build failed: %w", err)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	for _, lib := range []struct{ sub, name string }{
		{"world-engine", "utautts-world-engine." + ext},
		{"openjtalk-engine", "utautts-openjtalk-engine." + ext},
	} {
		src := filepath.Join(buildDir, lib.sub, lib.name)
		dst := filepath.Join(outDir, lib.name)
		if err := copyFile(src, dst); err != nil {
			return fmt.Errorf("copying %s: %w", lib.name, err)
		}
	}
	if _, err := ensureOpenJTalkDictionary(buildDir, outDir); err != nil {
		return err
	}
	if _, err := ensureUniG2PModel(filepath.Join(root, "build", "cache"), outDir); err != nil {
		return err
	}
	fmt.Printf("Built native engines at %s\n", outDir)
	return nil
}

func cmdNative(root string, args []string) error {
	fs := flag.NewFlagSet("native", flag.ContinueOnError)
	opts := nativeOptions{
		OutDir: filepath.Join(root, "runtime"),
	}
	fs.StringVar(&opts.OutDir, "out", opts.OutDir, "output runtime directory")
	fs.StringVar(&opts.QtToolsRoot, "qt-tools", "", "Qt Tools directory (Windows)")
	fs.StringVar(&opts.QtMinGWRoot, "qt-mingw", "", "Qt MinGW directory (Windows)")
	fs.StringVar(&opts.CMake, "cmake", "", "cmake executable")
	fs.StringVar(&opts.Ninja, "ninja", "", "ninja executable")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		opts.OutDir = fs.Arg(0)
	}
	return buildNativeEngines(root, opts)
}
