package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

type releaseOptions struct {
	Profile                 string
	OutDir                  string
	ExpectedVersion         string
	PreviousVersion         string
	PreviousUpdateSchema    int
	PreviousInstallLayout   int
	PreviousMigrationSchema int
	SkipTests               bool
	SkipPackageTest         bool
}

func parseReleaseFlags(name string, args []string) (releaseOptions, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	opts := releaseOptions{
		Profile:         "Full",
		ExpectedVersion: os.Getenv("UTAUTTS_RELEASE_VERSION"),
		PreviousVersion: os.Getenv("UTAUTTS_PREVIOUS_VERSION"),
		SkipTests:       os.Getenv("UTAUTTS_SKIP_TESTS") == "1",
		SkipPackageTest: os.Getenv("UTAUTTS_SKIP_PACKAGE_TEST") == "1",
	}
	fs.StringVar(&opts.Profile, "profile", opts.Profile, "packaging profile: Full or Japanese")
	fs.StringVar(&opts.OutDir, "out", "", "release output directory (default: release/)")
	fs.StringVar(&opts.ExpectedVersion, "expected-version", opts.ExpectedVersion, "expected release tag")
	fs.StringVar(&opts.PreviousVersion, "previous-version", opts.PreviousVersion, "previous release tag")
	fs.IntVar(&opts.PreviousUpdateSchema, "previous-update-schema", 0, "previous update_schema")
	fs.IntVar(&opts.PreviousInstallLayout, "previous-install-layout", 0, "previous install_layout")
	fs.IntVar(&opts.PreviousMigrationSchema, "previous-migration-schema", 0, "previous migration_schema")
	fs.BoolVar(&opts.SkipTests, "skip-tests", opts.SkipTests, "skip Go tests")
	fs.BoolVar(&opts.SkipPackageTest, "skip-package-test", opts.SkipPackageTest, "skip release package smoke test")
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if opts.OutDir == "" && fs.NArg() > 0 {
		opts.OutDir = fs.Arg(0)
	}
	if opts.Profile != "Full" && opts.Profile != "Japanese" {
		return opts, fmt.Errorf("invalid profile %q: expected Full or Japanese", opts.Profile)
	}
	return opts, nil
}

func resolveReleaseRoot(root, configured string) (string, error) {
	if strings.TrimSpace(configured) == "" {
		return filepath.Join(root, "release"), nil
	}
	abs, err := filepath.Abs(configured)
	if err != nil {
		return "", err
	}
	if err := ensureUnder(root, abs); err != nil {
		return "", fmt.Errorf("release output must be a subdirectory of the project: %w", err)
	}
	return abs, nil
}

func runGoChecks(root, goCmd string, env []string) error {
	pkgs := []string{".", "./cmd/...", "./internal/..."}
	testArgs := append([]string{"test"}, pkgs...)
	if err := runCmd(root, env, goCmd, testArgs...); err != nil {
		return err
	}
	vetArgs := append([]string{"vet"}, pkgs...)
	return runCmd(root, env, goCmd, vetArgs...)
}

func cmdTest(root string, args []string) error {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	env := withEnv(map[string]string{
		"GOCACHE": filepath.Join(root, "build", "go-cache"),
	})
	return runGoChecks(root, "go", env)
}

func stageModels(root, profile, goCmd string, env []string, packageDirs ...string) error {
	sourceModels := filepath.Join(root, "models")
	jsonModels, err := filepath.Glob(filepath.Join(sourceModels, "*.json"))
	if err != nil {
		return err
	}
	if len(jsonModels) == 0 {
		return fmt.Errorf("no bundled prosody models found under models/; install models with `go run ./cmd/tools/build install-model`")
	}
	readmePath := filepath.Join(sourceModels, "README.md")
	if !fileExists(readmePath) {
		return fmt.Errorf("models/README.md is required when bundling prosody models")
	}

	speechTimingDir := filepath.Join(root, "internal", "speechtiming")
	for _, pkgDir := range packageDirs {
		dstModels := filepath.Join(pkgDir, "models")
		if err := os.MkdirAll(dstModels, 0o755); err != nil {
			return err
		}
		for _, src := range jsonModels {
			if err := copyFile(src, filepath.Join(dstModels, filepath.Base(src))); err != nil {
				return err
			}
		}
		if err := copyFile(readmePath, filepath.Join(dstModels, "README.md")); err != nil {
			return err
		}
		if profile == "Full" {
			refSrc := filepath.Join(sourceModels, "reference")
			refDst := filepath.Join(dstModels, "reference")
			for _, rel := range referencePackageFiles {
				src := filepath.Join(refSrc, filepath.FromSlash(rel))
				if !fileExists(src) {
					return fmt.Errorf("reference model is missing: %s (run `go run ./cmd/tools/build models`)", src)
				}
				if err := copyFile(src, filepath.Join(refDst, filepath.FromSlash(rel))); err != nil {
					return err
				}
			}
		}
		if err := copyModelNotices(dstModels, speechTimingDir, pkgDir, root, false); err != nil {
			return err
		}
	}
	return nil
}

func stageToolFolders(root string, packageDirs ...string) error {
	for _, name := range []string{"resamplers", "wavtools"} {
		readmePath := filepath.Join(root, name, "README.md")
		if !fileExists(readmePath) {
			return fmt.Errorf("%s/README.md is required in the release package", name)
		}
		for _, pkgDir := range packageDirs {
			if err := copyFile(readmePath, filepath.Join(pkgDir, name, "README.md")); err != nil {
				return err
			}
		}
	}
	return nil
}

func stageBundledVoicebank(root, guiDir, serverDir string) error {
	voiceDir := filepath.Join(root, "voice")
	archives, err := filepath.Glob(filepath.Join(voiceDir, "*.zip"))
	if err != nil {
		return err
	}
	sort.Strings(archives)
	if len(archives) != 1 {
		return fmt.Errorf("expected exactly one bundled voicebank archive in %s, found %d", voiceDir, len(archives))
	}
	got, err := fileSHA256(archives[0])
	if err != nil {
		return err
	}
	if got != bundledVoicebankSHA256 {
		return fmt.Errorf("bundled voicebank hash mismatch: expected %s, got %s", bundledVoicebankSHA256, got)
	}
	guiVoiceDir := filepath.Join(guiDir, "voice")
	if err := extractCP932Zip(archives[0], guiVoiceDir); err != nil {
		return fmt.Errorf("extracting bundled voicebank: %w", err)
	}
	serverVoiceDir := filepath.Join(serverDir, "voice")
	if err := os.MkdirAll(serverVoiceDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(serverVoiceDir, "PUT_VOICEBANKS_HERE.txt"),
		[]byte("Place each UTAU voicebank in its own folder here.\n"), 0o644)
}

func stageDocsAndLegal(root, guiDir, serverDir, extraGuiNotice string) error {
	if err := copyDir(filepath.Join(root, "docs"), filepath.Join(guiDir, "docs")); err != nil {
		return err
	}
	guiFiles := []string{"LICENSE", "LICENSE-SCOPE.md", "README.md", "THIRD_PARTY_NOTICES.txt"}
	if extraGuiNotice != "" {
		guiFiles = append(guiFiles, extraGuiNotice)
	}
	for _, name := range guiFiles {
		if err := copyFile(filepath.Join(root, name), filepath.Join(guiDir, name)); err != nil {
			return err
		}
	}
	if err := copyFile(filepath.Join(root, "docs", "server.md"), filepath.Join(serverDir, "README.md")); err != nil {
		return err
	}
	for _, name := range []string{"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt"} {
		if err := copyFile(filepath.Join(root, name), filepath.Join(serverDir, name)); err != nil {
			return err
		}
	}
	return nil
}

var copyRelocPattern = regexp.MustCompile(`R_[A-Za-z0-9_]+_COPY\s`)

func validateReadelfOutput(relocs, dynamic, binaryPath string) error {
	if copyRelocPattern.MatchString(relocs) {
		return fmt.Errorf("COPY relocations are forbidden in %s; compile with -fPIC", binaryPath)
	}
	if strings.Contains(dynamic, "TEXTREL") {
		return fmt.Errorf("text relocations (TEXTREL) are forbidden in %s", binaryPath)
	}
	return nil
}

func checkLinuxRelocations(binaryPath string) error {
	env := withEnv(map[string]string{"LC_ALL": "C"})
	relocs, err := runCmdOutput(filepath.Dir(binaryPath), env, "readelf", "--relocs", "--wide", binaryPath)
	if err != nil {
		return err
	}
	dynamic, err := runCmdOutput(filepath.Dir(binaryPath), env, "readelf", "--dynamic", "--wide", binaryPath)
	if err != nil {
		return err
	}
	if err := validateReadelfOutput(relocs, dynamic, binaryPath); err != nil {
		return err
	}
	fmt.Printf("ELF relocation check passed: %s\n", binaryPath)
	return nil
}

func cmdCheckRelocations(args []string) error {
	fs := flag.NewFlagSet("check-relocations", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: go run ./cmd/tools/build check-relocations <elf-binary>")
	}
	return checkLinuxRelocations(fs.Arg(0))
}

func loadDotEnv(root string) {
	f, err := os.Open(filepath.Join(root, ".env"))
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(scanner.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func resetCMakeCacheForQt(buildDir, qtCMakeDir string) error {
	data, err := os.ReadFile(filepath.Join(buildDir, "CMakeCache.txt"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !cmakeCacheUsesOtherQt(string(data), qtCMakeDir) {
		return nil
	}
	fmt.Printf("Qt kit changed; removing the CMake cache in %s\n", buildDir)
	if err := os.Remove(filepath.Join(buildDir, "CMakeCache.txt")); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(buildDir, "CMakeFiles"))
}

func cmakeCacheUsesOtherQt(cache, qtCMakeDir string) bool {
	prefix := filepath.ToSlash(filepath.Clean(qtCMakeDir)) + "/"
	for line := range strings.SplitSeq(cache, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Qt6") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(key, ":")
		if !strings.HasSuffix(name, "_DIR") || value == "" || strings.HasSuffix(value, "-NOTFOUND") {
			continue
		}
		if !strings.HasPrefix(filepath.ToSlash(filepath.Clean(value)), prefix) {
			return true
		}
	}
	return false
}

func resolveLinuxQtRoot() (string, error) {
	configured := os.Getenv("QT_ROOT")
	if configured == "" {
		dataDir := os.Getenv("XDG_DATA_HOME")
		if dataDir == "" {
			if home, err := os.UserHomeDir(); err == nil {
				dataDir = filepath.Join(home, ".local", "share")
			}
		}
		if dataDir != "" {
			configured = findVersionedKit(filepath.Join(dataDir, "utautts", "qt"), "gcc_64", "lib/cmake/Qt6/Qt6Config.cmake")
		}
	}
	if configured == "" {
		return "", fmt.Errorf("the Qt kit was not found; run tools/setup-linux.sh or set QT_ROOT to a gcc_64 Qt kit")
	}
	abs, err := filepath.Abs(configured)
	if err != nil {
		return "", err
	}
	if !fileExists(filepath.Join(abs, "lib", "cmake", "Qt6", "Qt6Config.cmake")) || !fileExists(filepath.Join(abs, "lib", "libQt6Core.so.6")) {
		return "", fmt.Errorf("QT_ROOT=%s is not a gcc_64 Qt kit; the Linux package bundles Qt and cannot use the distribution's Qt", abs)
	}
	return abs, nil
}

func cmdWin(root string, args []string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("Windows release build must run on Windows")
	}
	opts, err := parseReleaseFlags("win", args)
	if err != nil {
		return err
	}
	timer := newStepTimer()

	meta, err := checkReleaseMetadata(checkOptions{
		AppInfoPath:             filepath.Join(root, "internal", "appinfo", "appinfo.json"),
		ExpectedVersion:         opts.ExpectedVersion,
		PreviousVersion:         opts.PreviousVersion,
		PreviousUpdateSchema:    opts.PreviousUpdateSchema,
		PreviousInstallLayout:   opts.PreviousInstallLayout,
		PreviousMigrationSchema: opts.PreviousMigrationSchema,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Release metadata OK: version=%s, update_schema=%d, migration_schema=%d, install_layout=%d\n",
		meta.Version, meta.UpdateSchema, meta.MigrationSchema, meta.InstallLayout)

	releaseRoot, err := resolveReleaseRoot(root, opts.OutDir)
	if err != nil {
		return err
	}
	guiDir := filepath.Join(releaseRoot, "UtauTTS")
	serverDir := filepath.Join(releaseRoot, "UtauTTS-Server")
	guiZip := filepath.Join(releaseRoot, "UtauTTS-win-x64.zip")
	serverZip := filepath.Join(releaseRoot, "UtauTTS-Server-win-x64.zip")

	if err := os.MkdirAll(releaseRoot, 0o755); err != nil {
		return err
	}
	for _, dir := range []string{guiDir, serverDir} {
		if err := resetDirUnder(releaseRoot, dir); err != nil {
			return err
		}
	}
	for _, dir := range []string{
		filepath.Join(guiDir, "tools"),
		filepath.Join(guiDir, "runtime"),
		filepath.Join(guiDir, "models"),
		filepath.Join(serverDir, "runtime"),
		filepath.Join(serverDir, "models"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	_ = os.Remove(guiZip)
	_ = os.Remove(serverZip)

	goEnv := withEnv(map[string]string{
		"GOCACHE": filepath.Join(root, "build", "go-cache"),
	})

	if opts.SkipTests {
		timer.step("Test (skipped)")
	} else {
		timer.step("Test")
		if err := runGoChecks(root, "go", goEnv); err != nil {
			return err
		}
	}

	timer.step("Build GUI package")
	if err := buildQtWin(root, qtWinOptions{OutDir: guiDir}); err != nil {
		return err
	}
	if err := runCmd(root, goEnv, "go", "build", "-trimpath", "-ldflags", "-s -w",
		"-o", filepath.Join(guiDir, "tools", "utautts-cli.exe"), "./cmd/utautts-cli"); err != nil {
		return err
	}
	if err := runCmd(root, goEnv, "go", "build", "-trimpath", "-ldflags", "-s -w",
		"-o", filepath.Join(guiDir, "tools", "utautts-ustx.exe"), "./cmd/tools/utautts-ustx"); err != nil {
		return err
	}

	timer.step("Build server package")
	serverExe := filepath.Join(serverDir, "utautts-server.exe")
	if err := runCmd(root, goEnv, "go", "build", "-trimpath", "-ldflags", "-s -w",
		"-o", serverExe, "./cmd/utautts-server"); err != nil {
		return err
	}
	if err := copyFile(serverExe, filepath.Join(guiDir, "utautts-server.exe")); err != nil {
		return err
	}

	timer.step("Build native engines")
	if err := buildNativeEngines(root, nativeOptions{OutDir: filepath.Join(guiDir, "runtime")}); err != nil {
		return err
	}
	if err := copyDir(filepath.Join(guiDir, "runtime"), filepath.Join(serverDir, "runtime")); err != nil {
		return err
	}

	if err := stageModels(root, opts.Profile, "go", goEnv, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageToolFolders(root, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageBundledVoicebank(root, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageDocsAndLegal(root, guiDir, serverDir, "THIRD_PARTY_NOTICES-WINDOWS-GUI.txt"); err != nil {
		return err
	}

	timer.step("Collect exact third-party licenses")
	qtAuditRoot := filepath.Join(root, "build", "license-audit", "Qt", "windows")
	if err := stageCommonLicenses(root, "go", goEnv, guiDir); err != nil {
		return fmt.Errorf("GUI common license collection failed: %w", err)
	}
	if err := collectQtLicenses(qtLicenseOptions{
		Root:        root,
		PackageRoot: guiDir,
		Platform:    "windows",
		ScanRoots:   []string{filepath.Join(guiDir, "app")},
		AuditDir:    qtAuditRoot,
	}); err != nil {
		return fmt.Errorf("GUI Qt license collection failed: %w", err)
	}
	if err := verifyQtSBOM(guiDir, qtAuditRoot, true); err != nil {
		return err
	}
	if err := stageCommonLicenses(root, "go", goEnv, serverDir); err != nil {
		return fmt.Errorf("Server third-party license collection failed: %w", err)
	}

	for _, pkgDir := range []string{guiDir, serverDir} {
		_ = filepath.WalkDir(pkgDir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(pkgDir, p)
			relSlash := filepath.ToSlash(rel)
			if strings.HasPrefix(relSlash, "licenses/") {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext == ".pdb" || ext == ".lib" || ext == ".exp" {
				return os.Remove(p)
			}
			return nil
		})
	}
	_ = os.RemoveAll(filepath.Join(guiDir, "app", "qmltooling"))

	timer.step("Compress packages")
	if err := createZip(guiDir, guiZip); err != nil {
		return err
	}
	if err := createZip(serverDir, serverZip); err != nil {
		return err
	}

	if opts.SkipPackageTest {
		timer.step("Test release packages (skipped)")
	} else {
		timer.step("Test release packages")
		pwsh, err := resolveTool("", "", "pwsh")
		if err != nil {
			pwsh, err = resolveTool("", "", "powershell")
			if err != nil {
				return err
			}
		}
		testScript := filepath.Join(root, "tools", "test-release-package.ps1")
		if err := runCmd(root, goEnv, pwsh, "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", testScript,
			"-ReleaseRoot", releaseRoot, "-Profile", opts.Profile); err != nil {
			return fmt.Errorf("release package smoke test failed: %w", err)
		}
	}

	fmt.Printf("Built Windows packages:\n  %s\n  %s\n", guiZip, serverZip)
	timer.printSummary()
	return nil
}

func cmdLinux(root string, args []string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("Linux release build must run on Linux (on Windows use `build.bat linux` for WSL)")
	}
	loadDotEnv(root)
	opts, err := parseReleaseFlags("linux", args)
	if err != nil {
		return err
	}
	timer := newStepTimer()

	meta, err := checkReleaseMetadata(checkOptions{
		AppInfoPath:             filepath.Join(root, "internal", "appinfo", "appinfo.json"),
		ExpectedVersion:         opts.ExpectedVersion,
		PreviousVersion:         opts.PreviousVersion,
		PreviousUpdateSchema:    opts.PreviousUpdateSchema,
		PreviousInstallLayout:   opts.PreviousInstallLayout,
		PreviousMigrationSchema: opts.PreviousMigrationSchema,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Release metadata OK: version=%s, update_schema=%d, migration_schema=%d, install_layout=%d\n",
		meta.Version, meta.UpdateSchema, meta.MigrationSchema, meta.InstallLayout)

	releaseRoot, err := resolveReleaseRoot(root, opts.OutDir)
	if err != nil {
		return err
	}
	guiDir := filepath.Join(releaseRoot, "UtauTTS-linux")
	serverDir := filepath.Join(releaseRoot, "UtauTTS-Server-linux")
	guiZip := filepath.Join(releaseRoot, "UtauTTS-linux-x64.zip")
	serverZip := filepath.Join(releaseRoot, "UtauTTS-Server-linux-x64.zip")

	cmakeBin, err := resolveTool(os.Getenv("CMAKE"), "", "cmake")
	if err != nil {
		return err
	}
	ninjaBin, err := resolveTool(os.Getenv("NINJA"), "", "ninja")
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("readelf"); err != nil {
		return fmt.Errorf("readelf is required; run tools/setup-linux.sh")
	}

	if err := os.MkdirAll(releaseRoot, 0o755); err != nil {
		return err
	}
	for _, dir := range []string{guiDir, serverDir} {
		if err := resetDirUnder(releaseRoot, dir); err != nil {
			return err
		}
	}
	for _, dir := range []string{
		filepath.Join(guiDir, "tools"),
		filepath.Join(guiDir, "runtime"),
		filepath.Join(guiDir, "models"),
		filepath.Join(serverDir, "runtime"),
		filepath.Join(serverDir, "models"),
		filepath.Join(root, "build", "native"),
		filepath.Join(root, "build", "qt-linux"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	_ = os.Remove(guiZip)
	_ = os.Remove(serverZip)

	goCache := os.Getenv("GOCACHE")
	if goCache == "" {
		goCache = filepath.Join(root, "build", "go-cache")
	}
	goModCache := os.Getenv("GOMODCACHE")
	if goModCache == "" {
		goModCache = filepath.Join(root, "build", "go-mod-cache")
	}
	envMap := map[string]string{
		"CGO_ENABLED": "1",
		"GOCACHE":     goCache,
		"GOMODCACHE":  goModCache,
	}
	qtRoot, err := resolveLinuxQtRoot()
	if err != nil {
		return err
	}
	qtCmakeArgs := []string{"-DQt6_DIR=" + filepath.Join(qtRoot, "lib", "cmake", "Qt6"), "-DCMAKE_PREFIX_PATH=" + qtRoot}
	envMap["PATH"] = prependPath(filepath.Join(qtRoot, "bin"))
	env := withEnv(envMap)

	if opts.SkipTests {
		timer.step("Test (skipped)")
	} else {
		timer.step("Test")
		if err := runGoChecks(root, "go", env); err != nil {
			return err
		}
	}

	timer.step("Build server and CLI")
	serverBin := filepath.Join(serverDir, "utautts-server")
	if err := runCmd(root, env, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", serverBin, "./cmd/utautts-server"); err != nil {
		return err
	}
	if err := copyFile(serverBin, filepath.Join(guiDir, "utautts-server")); err != nil {
		return err
	}
	for _, target := range []struct{ name, pkg string }{
		{"utautts-cli", "./cmd/utautts-cli"},
		{"utautts-ustx", "./cmd/tools/utautts-ustx"},
		{"utautts-updater", "./cmd/utautts-updater"},
	} {
		if err := runCmd(root, env, "go", "build", "-trimpath", "-ldflags=-s -w",
			"-o", filepath.Join(guiDir, "tools", target.name), target.pkg); err != nil {
			return err
		}
	}

	timer.step("Build native library and Qt GUI")
	nativeSo := filepath.Join(root, "build", "native", "libutautts_native.so")
	if err := runCmd(root, env, "go", "build", "-trimpath", "-buildmode=c-shared", "-ldflags=-s -w",
		"-o", nativeSo, "./cmd/utautts-native"); err != nil {
		return err
	}
	qtBuildDir := filepath.Join(root, "build", "qt-linux")
	if err := resetCMakeCacheForQt(qtBuildDir, filepath.Join(qtRoot, "lib", "cmake")); err != nil {
		return err
	}
	cmakeArgs := append([]string{
		"-S", filepath.Join(root, "qt"),
		"-B", qtBuildDir,
		"-DCMAKE_BUILD_TYPE=Release",
		"-G", "Ninja",
		"-DCMAKE_MAKE_PROGRAM=" + ninjaBin,
	}, qtCmakeArgs...)
	if err := runCmd(root, env, cmakeBin, cmakeArgs...); err != nil {
		return err
	}
	if err := runCmd(root, env, cmakeBin, "--build", qtBuildDir, "--config", "Release"); err != nil {
		return err
	}
	qtInstallDir := filepath.Join(root, "build", "qt-linux-install")
	if err := os.RemoveAll(qtInstallDir); err != nil {
		return err
	}
	if err := runCmd(root, env, cmakeBin, "--install", qtBuildDir, "--prefix", qtInstallDir); err != nil {
		return err
	}
	qtBin := filepath.Join(qtInstallDir, "utautts")
	if err := checkLinuxRelocations(qtBin); err != nil {
		return err
	}
	if err := copyFile(qtBin, filepath.Join(guiDir, "utautts")); err != nil {
		return err
	}
	if err := copyFile(nativeSo, filepath.Join(guiDir, "libutautts_native.so")); err != nil {
		return err
	}

	timer.step("Deploy Qt")
	if err := deployLinuxQt(linuxQtDeployOptions{
		QtRoot:     qtRoot,
		QMLRoots:   []string{filepath.Join(root, "qt", "qml"), filepath.Join(root, "qt", "style")},
		ImportDirs: []string{qtBuildDir},
		GUIDir:     guiDir,
		GUIBinary:  filepath.Join(guiDir, "utautts"),
	}); err != nil {
		return err
	}

	timer.step("Build native engines")
	if err := buildNativeEngines(root, nativeOptions{OutDir: filepath.Join(guiDir, "runtime"), CMake: cmakeBin, Ninja: ninjaBin}); err != nil {
		return err
	}
	if err := copyDir(filepath.Join(guiDir, "runtime"), filepath.Join(serverDir, "runtime")); err != nil {
		return err
	}

	timer.step("Models, voicebank, docs, and licenses")
	if err := stageModels(root, opts.Profile, "go", env, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageToolFolders(root, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageBundledVoicebank(root, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageDocsAndLegal(root, guiDir, serverDir, "THIRD_PARTY_NOTICES-LINUX-GUI.txt"); err != nil {
		return err
	}
	for _, pkgDir := range []string{guiDir, serverDir} {
		if err := stageCommonLicenses(root, "go", env, pkgDir); err != nil {
			return err
		}
	}
	if err := collectQtLicenses(qtLicenseOptions{
		Root:        root,
		PackageRoot: guiDir,
		Platform:    "linux",
		QtRoot:      qtRoot,
	}); err != nil {
		return err
	}

	for _, p := range []string{
		filepath.Join(guiDir, "utautts"),
		filepath.Join(guiDir, "libutautts_native.so"),
		filepath.Join(guiDir, "utautts-server"),
		filepath.Join(serverDir, "utautts-server"),
	} {
		_ = os.Chmod(p, 0o755)
	}
	if tools, err := filepath.Glob(filepath.Join(guiDir, "tools", "*")); err == nil {
		for _, p := range tools {
			_ = os.Chmod(p, 0o755)
		}
	}

	timer.step("Compress packages")
	if err := createZip(guiDir, guiZip); err != nil {
		return err
	}
	if err := createZip(serverDir, serverZip); err != nil {
		return err
	}

	if opts.SkipPackageTest {
		timer.step("Release smoke test (skipped)")
	} else {
		timer.step("Release smoke test")
		if err := runCmd(root, env, "bash", filepath.Join(root, "tools", "test-linux-package.sh"), releaseRoot); err != nil {
			return err
		}
	}

	fmt.Printf("Built Linux packages:\n  %s\n  %s\n", guiZip, serverZip)
	timer.printSummary()
	return nil
}

func pruneMacOSAppBundle(appPath string) error {
	controlsDir := filepath.Join(appPath, "Contents", "Resources", "qml", "QtQuick", "Controls")
	for _, style := range qtUnusedControlStyles {
		_ = os.RemoveAll(filepath.Join(controlsDir, style))
	}
	dialogDir := filepath.Join(appPath, "Contents", "Resources", "qml", "QtQuick", "Dialogs", "quickimpl", "qml")
	for _, style := range qtUnusedDialogStyles {
		_ = os.RemoveAll(filepath.Join(dialogDir, style))
	}
	var removeDirs []string
	err := filepath.WalkDir(appPath, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			lower := strings.ToLower(d.Name())
			if lower == "qtsvg.framework" || lower == "qtsvgwidgets.framework" || strings.HasSuffix(filepath.ToSlash(p), "/Resources/translations") {
				removeDirs = append(removeDirs, p)
				return filepath.SkipDir
			}
			return nil
		}
		if isPrunedQtFile(d.Name()) {
			return os.Remove(p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, d := range removeDirs {
		if err := os.RemoveAll(d); err != nil {
			return err
		}
	}
	return nil
}

func cmdMacOS(root string, args []string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("macOS release build must run on macOS")
	}
	opts, err := parseReleaseFlags("macos", args)
	if err != nil {
		return err
	}
	timer := newStepTimer()

	meta, err := checkReleaseMetadata(checkOptions{
		AppInfoPath:             filepath.Join(root, "internal", "appinfo", "appinfo.json"),
		ExpectedVersion:         opts.ExpectedVersion,
		PreviousVersion:         opts.PreviousVersion,
		PreviousUpdateSchema:    opts.PreviousUpdateSchema,
		PreviousInstallLayout:   opts.PreviousInstallLayout,
		PreviousMigrationSchema: opts.PreviousMigrationSchema,
	})
	if err != nil {
		return err
	}
	fmt.Printf("Release metadata OK: version=%s, update_schema=%d, migration_schema=%d, install_layout=%d\n",
		meta.Version, meta.UpdateSchema, meta.MigrationSchema, meta.InstallLayout)

	releaseRoot, err := resolveReleaseRoot(root, opts.OutDir)
	if err != nil {
		return err
	}
	guiDir := filepath.Join(releaseRoot, "UtauTTS-macos")
	serverDir := filepath.Join(releaseRoot, "UtauTTS-Server-macos")
	guiZip := filepath.Join(releaseRoot, "UtauTTS-mac-arm64.zip")
	serverZip := filepath.Join(releaseRoot, "UtauTTS-Server-mac-arm64.zip")

	cmakeBin, err := resolveTool(os.Getenv("CMAKE"), "", "cmake")
	if err != nil {
		return err
	}
	ninjaBin, err := resolveTool(os.Getenv("NINJA"), "", "ninja")
	if err != nil {
		return err
	}

	qtRoot := os.Getenv("QT_ROOT")
	if qtRoot == "" {
		if brew, err := exec.LookPath("brew"); err == nil {
			if out, err := runCmdOutput(root, nil, brew, "--prefix", "qt"); err == nil {
				qtRoot = out
			}
		}
	}
	if qtRoot == "" {
		return fmt.Errorf("QT_ROOT is required and must point to a Qt 6 installation")
	}
	qtRoot, err = filepath.Abs(qtRoot)
	if err != nil {
		return err
	}
	var qtConfig string
	_ = filepath.WalkDir(qtRoot, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(filepath.ToSlash(p), "/lib/cmake/Qt6/Qt6Config.cmake") && qtConfig == "" {
			qtConfig = p
		}
		return nil
	})
	macdeployqt := os.Getenv("QT_MACDEPLOYQT")
	if macdeployqt == "" {
		macdeployqt = filepath.Join(qtRoot, "bin", "macdeployqt")
	}
	if qtConfig == "" || !fileExists(macdeployqt) {
		return fmt.Errorf("Qt6Config.cmake or macdeployqt was not found below %s", qtRoot)
	}
	macArch := os.Getenv("MACOS_ARCH")
	if macArch == "" {
		macArch, _ = runCmdOutput(root, nil, "uname", "-m")
		if macArch == "" {
			macArch = "arm64"
		}
	}

	if err := os.MkdirAll(releaseRoot, 0o755); err != nil {
		return err
	}
	for _, dir := range []string{guiDir, serverDir} {
		if err := resetDirUnder(releaseRoot, dir); err != nil {
			return err
		}
	}
	for _, dir := range []string{
		filepath.Join(guiDir, "tools"),
		filepath.Join(guiDir, "runtime"),
		filepath.Join(guiDir, "models"),
		filepath.Join(serverDir, "runtime"),
		filepath.Join(serverDir, "models"),
		filepath.Join(root, "build", "native"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	_ = os.Remove(guiZip)
	_ = os.Remove(serverZip)

	goCache := os.Getenv("GOCACHE")
	if goCache == "" {
		goCache = filepath.Join(root, "build", "go-cache-macos")
	}
	goModCache := os.Getenv("GOMODCACHE")
	if goModCache == "" {
		goModCache = filepath.Join(root, "build", "go-mod-cache-macos")
	}
	env := withEnv(map[string]string{
		"CGO_ENABLED": "1",
		"GOCACHE":     goCache,
		"GOMODCACHE":  goModCache,
	})

	if opts.SkipTests {
		timer.step("Test (skipped)")
	} else {
		timer.step("Test")
		if err := runGoChecks(root, "go", env); err != nil {
			return err
		}
	}

	timer.step("Build CLI, updater, and server")
	serverBin := filepath.Join(serverDir, "utautts-server")
	if err := runCmd(root, env, "go", "build", "-trimpath", "-ldflags=-s -w", "-o", serverBin, "./cmd/utautts-server"); err != nil {
		return err
	}
	if err := copyFile(serverBin, filepath.Join(guiDir, "utautts-server")); err != nil {
		return err
	}
	for _, target := range []struct{ name, pkg string }{
		{"utautts-cli", "./cmd/utautts-cli"},
		{"utautts-ustx", "./cmd/tools/utautts-ustx"},
		{"utautts-updater", "./cmd/utautts-updater"},
	} {
		if err := runCmd(root, env, "go", "build", "-trimpath", "-ldflags=-s -w",
			"-o", filepath.Join(guiDir, "tools", target.name), target.pkg); err != nil {
			return err
		}
	}

	timer.step("Build native library and Qt app")
	nativeDylib := filepath.Join(root, "build", "native", "libutautts_native.dylib")
	if err := runCmd(root, env, "go", "build", "-trimpath", "-buildmode=c-shared", "-ldflags=-s -w",
		"-o", nativeDylib, "./cmd/utautts-native"); err != nil {
		return err
	}
	qtBuildDir := filepath.Join(root, "build", "qt-macos")
	if err := runCmd(root, env, cmakeBin,
		"-S", filepath.Join(root, "qt"),
		"-B", qtBuildDir,
		"-G", "Ninja",
		"-DCMAKE_BUILD_TYPE=Release",
		"-DCMAKE_MAKE_PROGRAM="+ninjaBin,
		"-DQt6_DIR="+filepath.Dir(qtConfig),
		"-DCMAKE_PREFIX_PATH="+qtRoot,
		"-DCMAKE_OSX_ARCHITECTURES="+macArch,
		"-DUTAUTTS_NATIVE_DIR="+filepath.Join(root, "build", "native")); err != nil {
		return err
	}
	if err := runCmd(root, env, cmakeBin, "--build", qtBuildDir, "--config", "Release"); err != nil {
		return err
	}
	if err := runCmd(root, env, cmakeBin, "--install", qtBuildDir, "--prefix", guiDir); err != nil {
		return err
	}

	var appPath string
	_ = filepath.WalkDir(guiDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && strings.EqualFold(d.Name(), "utautts.app") && appPath == "" {
			appPath = p
			return filepath.SkipDir
		}
		return nil
	})
	if appPath == "" || !dirExists(filepath.Join(appPath, "Contents", "MacOS")) {
		return fmt.Errorf("Qt macOS application bundle was not produced under %s", guiDir)
	}
	frameworksDir := filepath.Join(appPath, "Contents", "Frameworks")
	if err := os.MkdirAll(frameworksDir, 0o755); err != nil {
		return err
	}
	bundledNative := filepath.Join(frameworksDir, "libutautts_native.dylib")
	if err := copyFile(nativeDylib, bundledNative); err != nil {
		return err
	}
	appBin := filepath.Join(appPath, "Contents", "MacOS", "utautts")
	if err := runCmd(root, env, "install_name_tool", "-id", "@rpath/libutautts_native.dylib", bundledNative); err != nil {
		return err
	}
	_ = runCmd(root, env, "install_name_tool", "-change", nativeDylib, "@rpath/libutautts_native.dylib", appBin)
	_ = runCmd(root, env, "install_name_tool", "-change", "libutautts_native.dylib", "@rpath/libutautts_native.dylib", appBin)
	if err := runCmd(root, env, macdeployqt, appPath, "-qmldir="+filepath.Join(root, "qt", "qml")); err != nil {
		return err
	}
	if err := pruneMacOSAppBundle(appPath); err != nil {
		return err
	}

	timer.step("Build native engines")
	if err := buildNativeEngines(root, nativeOptions{OutDir: filepath.Join(guiDir, "runtime"), CMake: cmakeBin, Ninja: ninjaBin}); err != nil {
		return err
	}
	if err := copyDir(filepath.Join(guiDir, "runtime"), filepath.Join(serverDir, "runtime")); err != nil {
		return err
	}

	timer.step("Models, voicebank, docs, and licenses")
	if err := stageModels(root, opts.Profile, "go", env, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageToolFolders(root, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageBundledVoicebank(root, guiDir, serverDir); err != nil {
		return err
	}
	if err := stageDocsAndLegal(root, guiDir, serverDir, "THIRD_PARTY_NOTICES-MACOS-GUI.txt"); err != nil {
		return err
	}
	for _, pkgDir := range []string{guiDir, serverDir} {
		if err := stageCommonLicenses(root, "go", env, pkgDir); err != nil {
			return err
		}
	}
	qtAuditRoot := filepath.Join(root, "build", "license-audit", "Qt", "macos")
	if err := collectQtLicenses(qtLicenseOptions{
		Root:        root,
		PackageRoot: guiDir,
		Platform:    "macos",
		QtRoot:      qtRoot,
		ScanRoots:   []string{appPath},
		AuditDir:    qtAuditRoot,
	}); err != nil {
		return err
	}
	if err := verifyQtSBOM(guiDir, qtAuditRoot, true); err != nil {
		return err
	}

	_ = os.Chmod(appBin, 0o755)
	_ = os.Chmod(filepath.Join(guiDir, "utautts-server"), 0o755)
	_ = os.Chmod(serverBin, 0o755)

	timer.step("Compress packages")
	if err := createZip(guiDir, guiZip); err != nil {
		return err
	}
	if err := createZip(serverDir, serverZip); err != nil {
		return err
	}

	if opts.SkipPackageTest {
		timer.step("Release smoke test (skipped)")
	} else {
		timer.step("Release smoke test")
		if err := runCmd(root, env, "bash", filepath.Join(root, "tools", "test-macos-package.sh"), releaseRoot); err != nil {
			return err
		}
	}

	fmt.Printf("Built macOS packages:\n  %s\n  %s\n", guiZip, serverZip)
	timer.printSummary()
	return nil
}
