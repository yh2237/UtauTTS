package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func cmdWebGo(root string, args []string) error {
	fs := flag.NewFlagSet("web-go", flag.ContinueOnError)
	referenceDir := os.Getenv("UTAUTTS_WEB_REFERENCE")
	fs.StringVar(&referenceDir, "reference", referenceDir, "optional web reference ONNX directory to copy into web/dist/reference")
	if err := fs.Parse(args); err != nil {
		return err
	}

	webDir := filepath.Join(root, "web")
	distDir := filepath.Join(webDir, "dist")
	modelsDist := filepath.Join(distDir, "models")
	if err := os.MkdirAll(modelsDist, 0o755); err != nil {
		return err
	}

	wasmEnv := withEnv(map[string]string{
		"CGO_ENABLED": "0",
		"GOOS":        "js",
		"GOARCH":      "wasm",
	})
	if err := runCmd(root, wasmEnv, "go", "build", "-trimpath", "-ldflags", "-s -w",
		"-o", filepath.Join(distDir, "utautts.wasm"), "./cmd/utautts-wasm"); err != nil {
		return err
	}

	goroot, err := runCmdOutput(root, nil, "go", "env", "GOROOT")
	if err != nil {
		return err
	}
	if err := copyFile(filepath.Join(goroot, "lib", "wasm", "wasm_exec.js"), filepath.Join(distDir, "wasm_exec.js")); err != nil {
		return err
	}
	for _, js := range []string{"fs-shim.js", "openjtalk-bridge.js", "world-bridge.js", "reference-inference.js"} {
		if err := copyFile(filepath.Join(webDir, js), filepath.Join(distDir, js)); err != nil {
			return err
		}
	}

	ortDir := filepath.Join(distDir, "ort")
	ortVerFile := filepath.Join(ortDir, "version")
	curVer, _ := os.ReadFile(ortVerFile)
	if !fileExists(filepath.Join(ortDir, "ort.wasm.min.js")) || !fileExists(filepath.Join(ortDir, "ort-wasm-simd-threaded.asyncify.wasm")) || strings.TrimSpace(string(curVer)) != ortVersion {
		tmpTgz := filepath.Join(os.TempDir(), "onnxruntime-web-"+ortVersion+".tgz")
		if err := downloadVerified(ortURL, tmpTgz, ortSHA256); err != nil {
			return err
		}
		_ = os.RemoveAll(ortDir)
		if err := os.MkdirAll(ortDir, 0o755); err != nil {
			return err
		}
		if err := extractTarGz(tmpTgz, ortDir, 2, ortExtractFiles); err != nil {
			_ = os.Remove(tmpTgz)
			return fmt.Errorf("extracting onnxruntime-web: %w", err)
		}
		_ = os.Remove(tmpTgz)
		if err := os.WriteFile(ortVerFile, []byte(ortVersion+"\n"), 0o644); err != nil {
			return err
		}
	}

	if referenceDir != "" {
		refDst := filepath.Join(distDir, "reference")
		_ = os.RemoveAll(refDst)
		if err := copyDir(referenceDir, refDst); err != nil {
			return fmt.Errorf("copying web reference models: %w", err)
		}
	}

	if existing, err := filepath.Glob(filepath.Join(modelsDist, "*.json")); err == nil {
		for _, p := range existing {
			_ = os.Remove(p)
		}
	}
	modelFiles, err := filepath.Glob(filepath.Join(root, "models", "*.json"))
	if err != nil {
		return err
	}
	sort.Strings(modelFiles)
	var modelNames []string
	for _, src := range modelFiles {
		name := filepath.Base(src)
		if err := copyFile(src, filepath.Join(modelsDist, name)); err != nil {
			return err
		}
		modelNames = append(modelNames, name)
	}
	manifestBytes, err := json.Marshal(struct {
		Models []string `json:"models"`
	}{Models: modelNames})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(modelsDist, "manifest.json"), manifestBytes, 0o644); err != nil {
		return err
	}
	fmt.Printf("Bundled models: %s\n", strings.Join(modelNames, ", "))

	voiceZips, _ := filepath.Glob(filepath.Join(root, "voice", "*.zip"))
	sort.Strings(voiceZips)
	voiceDst := filepath.Join(distDir, "voice")
	_ = os.RemoveAll(voiceDst)
	if len(voiceZips) > 1 {
		return fmt.Errorf("expected at most one bundled voicebank archive in voice/, found %d", len(voiceZips))
	}
	if len(voiceZips) > 0 {
		stageRel := filepath.Join("out", fmt.Sprintf("web-voice-%d", os.Getpid()))
		stageAbs := filepath.Join(root, stageRel)
		_ = os.RemoveAll(stageAbs)
		defer os.RemoveAll(stageAbs)
		if err := runCmd(root, nil, "go", "run", "./cmd/tools/build-voice", voiceZips[0], stageRel); err != nil {
			return fmt.Errorf("voicebank packaging failed: %w", err)
		}
		if err := os.MkdirAll(voiceDst, 0o755); err != nil {
			return err
		}
		if err := copyDir(stageAbs, voiceDst); err != nil {
			return err
		}
	} else {
		fmt.Println("No bundled voicebank zip found under voice/")
	}

	fmt.Printf("Built %s\n", distDir)
	return nil
}

func cmdWebWorld(root string, args []string) error {
	fs := flag.NewFlagSet("web-world", flag.ContinueOnError)
	emxx := os.Getenv("EMXX")
	if emxx == "" {
		emxx = "em++"
	}
	fs.StringVar(&emxx, "emxx", emxx, "em++ compiler executable")
	if err := fs.Parse(args); err != nil {
		return err
	}

	outDir := filepath.Join(root, "web", "dist", "world")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	worldSrc := filepath.Join(root, "third_party", "world", "src")
	sources := []string{
		filepath.Join(root, "native", "world-engine", "world_engine.cpp"),
		filepath.Join(root, "native", "world-engine", "dsp_wasm.cpp"),
		filepath.Join(worldSrc, "cheaptrick.cpp"),
		filepath.Join(worldSrc, "common.cpp"),
		filepath.Join(worldSrc, "d4c.cpp"),
		filepath.Join(worldSrc, "fft.cpp"),
		filepath.Join(worldSrc, "harvest.cpp"),
		filepath.Join(worldSrc, "matlabfunctions.cpp"),
		filepath.Join(worldSrc, "synthesis.cpp"),
	}
	exported := "_UtauTTSWorldF0,_UtauTTSWorldAnalysisShape,_UtauTTSWorldAnalyze,_UtauTTSWorldSynthesize,_UtauTTSWorldAnalyzeFlat,_UtauTTSWorldAnalyzeD4CFlat,_UtauTTSWorldSynthesizeFlat,_UtauTTSWorldSetThreads,_UtauTTSDspTCNCreate,_UtauTTSDspTCNRun,_UtauTTSDspResample,_UtauTTSDspFrameTCNCreate,_UtauTTSDspFrameTCNRun,_malloc,_free"

	commonFlags := []string{"-O3", "-flto", "-msimd128", "-std=c++17", "-I" + worldSrc}
	commonFlags = append(commonFlags, sources...)
	commonFlags = append(commonFlags,
		"-fexceptions",
		"-sMODULARIZE=1",
		"-sENVIRONMENT=web,worker,node",
		"-sALLOW_MEMORY_GROWTH=1",
		"-sSTACK_SIZE=16MB",
		"-sEXPORTED_RUNTIME_METHODS=ccall,cwrap,UTF8ToString,HEAPF64,HEAPF32,HEAP32,HEAPU8",
		"-sEXPORTED_FUNCTIONS="+exported,
	)

	stArgs := append(append([]string(nil), commonFlags...),
		"-sEXPORT_NAME=createUtauTTSWorld",
		"-o", filepath.Join(outDir, "utautts-world.js"),
	)
	if err := runCmd(root, nil, emxx, stArgs...); err != nil {
		return err
	}

	mtArgs := append(append([]string(nil), commonFlags...),
		"-pthread",
		"-sPTHREAD_POOL_SIZE=Math.min(8,Math.max(2,(typeof navigator!=='undefined'&&navigator.hardwareConcurrency)||4))",
		"-sPTHREAD_POOL_SIZE_STRICT=2",
		"-sINITIAL_MEMORY=134217728",
		"-sMAXIMUM_MEMORY=1073741824",
		"-sEXPORT_NAME=createUtauTTSWorldMT",
		"-o", filepath.Join(outDir, "utautts-world-mt.js"),
	)
	if err := runCmd(root, nil, emxx, mtArgs...); err != nil {
		return err
	}
	fmt.Printf("Built %s\n", outDir)
	return nil
}

func cmdWebOpenJTalk(root string, args []string) error {
	fs := flag.NewFlagSet("web-openjtalk", flag.ContinueOnError)
	dictSrc := os.Getenv("OPENJTALK_DICT")
	if dictSrc == "" {
		dictSrc = filepath.Join(root, "runtime", openJTalkDictName)
	}
	fs.StringVar(&dictSrc, "dict", dictSrc, "path to open_jtalk_dic_utf_8-1.11 directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	jtalkDir := filepath.Join(root, "third_party", "open_jtalk", "src")
	buildDir := filepath.Join(root, "build", "openjtalk-wasm")
	outDir := filepath.Join(root, "web", "dist", "openjtalk")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	ninjaBin, _ := resolveTool(os.Getenv("NINJA"), filepath.Join(root, ".qt", "Tools", "Ninja", "ninja.exe"), "ninja")
	env := os.Environ()
	if ninjaBin != "" {
		env = withEnv(map[string]string{"PATH": prependPath(filepath.Dir(ninjaBin))})
	}

	if !fileExists(filepath.Join(buildDir, "build.ninja")) {
		if err := runCmd(root, env, "emcmake", "cmake", "-G", "Ninja",
			"-S", jtalkDir, "-B", buildDir,
			"-DBUILD_SHARED_LIBS=OFF", "-DBUILD_PROGRAMS=OFF",
			"-DCMAKE_BUILD_TYPE=Release", "-DCMAKE_POLICY_VERSION_MINIMUM=3.5"); err != nil {
			return fmt.Errorf("emcmake configure failed: %w", err)
		}
	}
	if err := runCmd(root, env, "cmake", "--build", buildDir, "--target", "openjtalk"); err != nil {
		return fmt.Errorf("openjtalk build failed: %w", err)
	}
	libPath := filepath.Join(buildDir, "libopenjtalk.a")
	if !fileExists(libPath) {
		return fmt.Errorf("libopenjtalk.a was not produced at %s", libPath)
	}

	includeDirs := []string{
		"jpcommon", "mecab/src", "mecab2njd", "njd", "njd2jpcommon",
		"njd_set_accent_phrase", "njd_set_accent_type", "njd_set_digit",
		"njd_set_long_vowel", "njd_set_pronunciation", "njd_set_unvoiced_vowel", "text2mecab",
	}
	emArgs := []string{"-O3", "-msimd128", "-std=c++17",
		filepath.Join(root, "native", "openjtalk-engine", "openjtalk_engine.cpp"),
		libPath,
	}
	for _, d := range includeDirs {
		emArgs = append(emArgs, "-I"+filepath.Join(jtalkDir, filepath.FromSlash(d)))
	}
	emArgs = append(emArgs,
		"-DHAVE_CONFIG_H", "-DDIC_VERSION=102", "-DCHARSET_UTF_8",
		"-DMECAB_UTF8_USE_ONLY", "-DMECAB_CHARSET=utf-8",
		"-fexceptions",
		"-sMODULARIZE=1",
		"-sEXPORT_NAME=createUtauTTSOpenJTalk",
		"-sENVIRONMENT=web,worker,node",
		"-sFORCE_FILESYSTEM=1",
		"-sALLOW_MEMORY_GROWTH=1",
		"-sSTACK_SIZE=8MB",
		"-sEXPORTED_RUNTIME_METHODS=ccall,cwrap,FS,HEAPF64,HEAPU8,UTF8ToString,stringToUTF8,lengthBytesUTF8",
		"-sEXPORTED_FUNCTIONS=_UtauTTSOpenJTalkInit,_UtauTTSOpenJTalkRun,_UtauTTSOpenJTalkError,_malloc,_free",
		"-o", filepath.Join(outDir, "utautts-openjtalk.js"),
	)
	if err := runCmd(root, env, "em++", emArgs...); err != nil {
		return fmt.Errorf("em++ link failed: %w", err)
	}

	if !dirExists(dictSrc) {
		fmt.Fprintf(os.Stderr, "warning: dictionary not found, skipping staging: %s\n", dictSrc)
	} else {
		dictOut := filepath.Join(outDir, "dict")
		if err := os.MkdirAll(dictOut, 0o755); err != nil {
			return err
		}
		entries, err := os.ReadDir(dictSrc)
		if err != nil {
			return err
		}
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			src := filepath.Join(dictSrc, e.Name())
			dst := filepath.Join(dictOut, e.Name())
			srcInfo, err := e.Info()
			if err != nil {
				return err
			}
			if dstInfo, err := os.Stat(dst); err != nil || dstInfo.Size() != srcInfo.Size() {
				if err := copyFile(src, dst); err != nil {
					return err
				}
			}
			names = append(names, e.Name())
		}
		sort.Strings(names)
		manifestBytes, err := json.MarshalIndent(struct {
			Files []string `json:"files"`
		}{Files: names}, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, "dict-manifest.json"), manifestBytes, 0o644); err != nil {
			return err
		}
		fmt.Printf("Staged dictionary: %d files\n", len(names))
	}

	fmt.Printf("Built %s\n", outDir)
	return nil
}

func resolveQtWasmDir(root, configured string) (string, error) {
	if configured == "" {
		configured = os.Getenv("QT_WASM_DIR")
	}
	marker := "bin/qt-cmake"
	if runtime.GOOS == "windows" {
		marker = "bin/qt-cmake.bat"
	}
	if configured != "" {
		abs, err := filepath.Abs(configured)
		if err != nil {
			return "", err
		}
		if !fileExists(filepath.Join(abs, filepath.FromSlash(marker))) {
			return "", fmt.Errorf("qt-cmake was not found under QT_WASM_DIR=%s", abs)
		}
		return abs, nil
	}
	searchRoots := []string{filepath.Join(root, ".qt"), filepath.Join(root, ".qt-wasm")}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		searchRoots = append(searchRoots, filepath.Join(home, "Qt-wasm"), filepath.Join(home, "Qt"))
	}
	if runtime.GOOS == "windows" {
		searchRoots = append(searchRoots, `C:\Qt`)
	}
	for _, base := range searchRoots {
		if found := findVersionedKit(base, "wasm_singlethread", marker); found != "" {
			return found, nil
		}
	}
	return "", fmt.Errorf("Qt WebAssembly kit was not found; set QT_WASM_DIR (e.g. .../6.8.3/wasm_singlethread)")
}

func resolveQtHostPath(root, configured string) (string, error) {
	if configured == "" {
		configured = os.Getenv("QT_HOST_PATH")
	}
	if configured == "" {
		configured = os.Getenv("QT_ROOT")
	}
	if configured != "" {
		abs, err := filepath.Abs(configured)
		if err != nil {
			return "", err
		}
		return abs, nil
	}
	sub := "gcc_64"
	switch runtime.GOOS {
	case "windows":
		sub = "mingw_64"
	case "darwin":
		sub = "macos"
	}
	for _, base := range []string{filepath.Join(root, ".qt"), filepath.Join(root, ".qt-host")} {
		if found := findVersionedKit(base, sub, "lib/cmake/Qt6/Qt6Config.cmake"); found != "" {
			return found, nil
		}
	}
	return "", fmt.Errorf("desktop Qt host kit was not found; set QT_HOST_PATH")
}

func cmdWebQt(root string, args []string) error {
	fs := flag.NewFlagSet("web-qt", flag.ContinueOnError)
	qtWasmArg := ""
	qtHostArg := ""
	fs.StringVar(&qtWasmArg, "qt-wasm", "", "Qt wasm kit directory (default: QT_WASM_DIR or auto-detect)")
	fs.StringVar(&qtHostArg, "qt-host", "", "Qt host kit directory (default: QT_HOST_PATH or auto-detect)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	qtWasm, err := resolveQtWasmDir(root, qtWasmArg)
	if err != nil {
		return err
	}
	qtHost, err := resolveQtHostPath(root, qtHostArg)
	if err != nil {
		return err
	}

	qtCmake := filepath.Join(qtWasm, "bin", "qt-cmake")
	if runtime.GOOS == "windows" {
		qtCmake += ".bat"
	}

	ninjaBin, _ := resolveTool(os.Getenv("NINJA"), filepath.Join(root, ".qt", "Tools", "Ninja", "ninja.exe"), "ninja")
	envMap := map[string]string{"CMAKE_GENERATOR": "Ninja"}
	if ninjaBin != "" {
		envMap["PATH"] = prependPath(filepath.Dir(ninjaBin))
	}
	env := withEnv(envMap)

	buildDir := filepath.Join(root, "build", "qt-wasm")
	releaseDir := filepath.Join(root, "build", "web-release")

	cmakeArgs := []string{
		"-G", "Ninja",
		"-S", filepath.Join(root, "qt"),
		"-B", buildDir,
		"-DCMAKE_BUILD_TYPE=Release",
		"-DQT_HOST_PATH=" + qtHost,
	}
	if ninjaBin != "" {
		cmakeArgs = append(cmakeArgs, "-DCMAKE_MAKE_PROGRAM="+ninjaBin)
	}
	if err := runCmd(root, env, qtCmake, cmakeArgs...); err != nil {
		return fmt.Errorf("qt-cmake configure failed: %w", err)
	}
	if err := runCmd(root, env, "cmake", "--build", buildDir); err != nil {
		return fmt.Errorf("cmake build failed: %w", err)
	}

	if err := resetDirUnder(filepath.Join(root, "build"), releaseDir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(releaseDir, "web"), 0o755); err != nil {
		return err
	}
	for _, name := range []string{
		"index.html", "engine-loader.js", "engine-worker.js",
		"asset-paths.js", "bootstrap.js", "utautts.js", "utautts.wasm", "qtloader.js",
	} {
		if err := copyFile(filepath.Join(buildDir, name), filepath.Join(releaseDir, name)); err != nil {
			return err
		}
	}
	if err := copyDir(filepath.Join(root, "web", "dist"), filepath.Join(releaseDir, "web", "dist")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(releaseDir, "config.js"), []byte("globalThis.UtauTTSConfig = {};\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("Assembled %s\n", releaseDir)
	return nil
}

func cmdWeb(root string, args []string) error {
	fs := flag.NewFlagSet("web", flag.ContinueOnError)
	skipBridges := false
	skipQt := false
	referenceDir := os.Getenv("UTAUTTS_WEB_REFERENCE")
	qtWasmArg := ""
	qtHostArg := ""
	fs.BoolVar(&skipBridges, "skip-bridges", false, "skip rebuilding WORLD and Open JTalk WASM bridges")
	fs.BoolVar(&skipQt, "skip-qt", false, "skip rebuilding Qt WebAssembly UI")
	fs.StringVar(&referenceDir, "reference", referenceDir, "optional web reference ONNX directory")
	fs.StringVar(&qtWasmArg, "qt-wasm", "", "Qt wasm kit directory")
	fs.StringVar(&qtHostArg, "qt-host", "", "Qt host kit directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	timer := newStepTimer()
	timer.step("Build Go WASM")
	goArgs := []string{}
	if referenceDir != "" {
		goArgs = append(goArgs, "-reference", referenceDir)
	}
	if err := cmdWebGo(root, goArgs); err != nil {
		return err
	}

	if !skipBridges {
		if _, err := exec.LookPath("em++"); err != nil {
			return fmt.Errorf("em++ was not found in PATH; activate emsdk first (or pass -skip-bridges)")
		}
		timer.step("Build WORLD WASM")
		if err := cmdWebWorld(root, nil); err != nil {
			return err
		}
		timer.step("Build Open JTalk WASM")
		if err := cmdWebOpenJTalk(root, nil); err != nil {
			return err
		}
	}

	if !skipQt {
		timer.step("Build Qt WebAssembly UI")
		qtArgs := []string{}
		if qtWasmArg != "" {
			qtArgs = append(qtArgs, "-qt-wasm", qtWasmArg)
		}
		if qtHostArg != "" {
			qtArgs = append(qtArgs, "-qt-host", qtHostArg)
		}
		if err := cmdWebQt(root, qtArgs); err != nil {
			return err
		}
	}

	timer.printSummary()
	return nil
}
