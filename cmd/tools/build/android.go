package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type androidOptions struct {
	SkipNative bool
	StageOnly  bool
	Release    bool
	QtAndroid  string
	QtHost     string
	SDK        string
	NDK        string
	JavaHome   string
	CMake      string
	Ninja      string
}

type androidToolchain struct {
	SDK       string
	NDK       string
	NDKHost   string
	QtAndroid string
	QtHost    string
	JavaHome  string
	CMake     string
	Ninja     string
	QtCmake   string
	ToolsRoot string
}

const androidABI = "arm64-v8a"
const androidPlatformLevel = "android-26"
const androidRuntimeZipName = "utautts-runtime.zip"
const androidReleaseAPKName = "UtauTTS-android-arm64.apk"

var androidKeystoreEnv = []string{"QT_ANDROID_KEYSTORE_PATH", "QT_ANDROID_KEYSTORE_ALIAS", "QT_ANDROID_KEYSTORE_STORE_PASS", "QT_ANDROID_KEYSTORE_KEY_PASS"}

func cmdAndroid(root string, args []string) error {
	fs := flag.NewFlagSet("android", flag.ContinueOnError)
	var opts androidOptions
	fs.BoolVar(&opts.SkipNative, "skip-native", false, "reuse already built native libraries and runtime assets")
	fs.BoolVar(&opts.StageOnly, "stage-only", false, "stage native libraries and Android assets without running CMake/Gradle")
	fs.BoolVar(&opts.Release, "release", false, "build a release APK signed with the keystore given by "+strings.Join(androidKeystoreEnv, ", "))
	fs.StringVar(&opts.QtAndroid, "qt-android", "", "Qt for Android kit directory (default: QT_ANDROID_ROOT or .qt/<version>/android_arm64_v8a)")
	fs.StringVar(&opts.QtHost, "qt-host", "", "desktop Qt host kit directory (default: QT_HOST_PATH or .qt/<version>/mingw_64)")
	fs.StringVar(&opts.SDK, "sdk", "", "Android SDK root (default: ANDROID_SDK_ROOT / ANDROID_HOME)")
	fs.StringVar(&opts.NDK, "ndk", "", "Android NDK root (default: ANDROID_NDK_ROOT / <sdk>/ndk/<latest>)")
	fs.StringVar(&opts.JavaHome, "java-home", "", "JDK root (default: JAVA_HOME)")
	fs.StringVar(&opts.CMake, "cmake", "", "cmake executable")
	fs.StringVar(&opts.Ninja, "ninja", "", "ninja executable")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if opts.Release {
		for _, key := range androidKeystoreEnv {
			if strings.TrimSpace(os.Getenv(key)) == "" {
				return fmt.Errorf("-release needs %s", key)
			}
		}
		if !fileExists(os.Getenv("QT_ANDROID_KEYSTORE_PATH")) {
			return fmt.Errorf("keystore was not found: %s", os.Getenv("QT_ANDROID_KEYSTORE_PATH"))
		}
	}

	timer := newStepTimer()
	tc, err := resolveAndroidToolchain(root, opts)
	if err != nil {
		return err
	}
	env := androidEnv(tc)

	runtimeLibDir := filepath.Join(root, "build", "android-runtime", "lib", androidABI)
	if !opts.SkipNative {
		timer.step("Build WORLD and Open JTalk for Android arm64")
		if err := buildAndroidNativeEngines(root, tc, env); err != nil {
			return err
		}
		timer.step("Build Go engine shared library for Android arm64")
		if err := buildGoAndroidLibrary(root, tc); err != nil {
			return err
		}
	}
	for _, name := range []string{"libutautts_native.so", "libutautts-world-engine.so", "libutautts-openjtalk-engine.so"} {
		if !fileExists(filepath.Join(runtimeLibDir, name)) {
			return fmt.Errorf("%s was not found in %s; rerun without -skip-native", name, runtimeLibDir)
		}
	}

	timer.step("Stage Android runtime assets")
	runtimeZip, runtimeID, err := stageAndroidRuntimeAssets(root, filepath.Join(root, "build", "android-assets"))
	if err != nil {
		return err
	}
	packageDir := filepath.Join(root, "build", "android-package")
	if err := stageAndroidPackage(root, packageDir, runtimeZip); err != nil {
		return err
	}
	fmt.Printf("Android runtime id: %s\n", runtimeID)
	if opts.StageOnly {
		fmt.Printf("Staged Android package source at %s\n", packageDir)
		return nil
	}

	timer.step("Configure Qt for Android")
	buildDir := filepath.Join(root, "build", "qt-android")
	if err := configureAndroidQt(root, tc, env, buildDir, packageDir, runtimeID, opts.Release); err != nil {
		return err
	}
	timer.step("Build Android APK")
	for _, stale := range []string{"libs", "assets", "utautts.apk", "build/outputs/apk"} {
		if err := os.RemoveAll(filepath.Join(buildDir, "android-build", filepath.FromSlash(stale))); err != nil {
			return fmt.Errorf("cleaning stale Android build directory %s: %w", stale, err)
		}
	}
	apkEnv := env
	if !opts.Release {
		userHome := filepath.Join(buildDir, "android-user-home")
		if err := os.MkdirAll(userHome, 0o755); err != nil {
			return err
		}
		if err := copyFile(filepath.Join(root, "android", "debug.keystore"), filepath.Join(userHome, "debug.keystore")); err != nil {
			return fmt.Errorf("staging debug keystore: %w", err)
		}
		apkEnv = append(apkEnv, "ANDROID_USER_HOME="+userHome)
	}
	if err := runCmd(root, apkEnv, tc.CMake, "--build", buildDir, "--target", "apk"); err != nil {
		return fmt.Errorf("Android APK build failed: %w", err)
	}
	apk, err := findAndroidAPK(buildDir)
	if err != nil {
		return err
	}
	releaseAPK := filepath.Join(root, "release", androidReleaseAPKName)
	if err := os.MkdirAll(filepath.Dir(releaseAPK), 0o755); err != nil {
		return err
	}
	if err := copyFile(apk, releaseAPK); err != nil {
		return fmt.Errorf("copying APK to %s: %w", releaseAPK, err)
	}
	info, err := os.Stat(releaseAPK)
	if err != nil {
		return err
	}
	fmt.Printf("Built %s (%.1f MiB)\n", releaseAPK, float64(info.Size())/(1024*1024))
	timer.printSummary()
	return nil
}

func androidEnv(tc androidToolchain) []string {
	envMap := map[string]string{
		"ANDROID_HOME":     tc.SDK,
		"ANDROID_SDK_ROOT": tc.SDK,
		"ANDROID_NDK_ROOT": tc.NDK,
		"ANDROID_NDK_HOME": tc.NDK,
		"QT_HOST_PATH":     tc.QtHost,
	}
	if tc.JavaHome != "" {
		envMap["JAVA_HOME"] = tc.JavaHome
	}
	pathParts := []string{}
	if tc.CMake != "" {
		pathParts = append(pathParts, filepath.Dir(tc.CMake))
	}
	if tc.Ninja != "" {
		pathParts = append(pathParts, filepath.Dir(tc.Ninja))
	}
	if tc.QtHost != "" {
		pathParts = append(pathParts, filepath.Join(tc.QtHost, "bin"))
	}
	if tc.QtAndroid != "" {
		pathParts = append(pathParts, filepath.Join(tc.QtAndroid, "bin"))
	}
	if tc.JavaHome != "" {
		pathParts = append(pathParts, filepath.Join(tc.JavaHome, "bin"))
	}
	if tc.NDKHost != "" {
		pathParts = append(pathParts, filepath.Join(tc.NDKHost, "bin"))
	}
	if len(pathParts) > 0 {
		envMap["PATH"] = prependPath(pathParts...)
	}
	return withEnv(envMap)
}

func resolveAndroidToolchain(root string, opts androidOptions) (androidToolchain, error) {
	var tc androidToolchain
	var err error
	if opts.SDK != "" {
		tc.SDK, err = filepath.Abs(opts.SDK)
	} else {
		tc.SDK = resolveAndroidSDK()
	}
	if tc.SDK == "" || !dirExists(tc.SDK) {
		return tc, fmt.Errorf("Android SDK was not found; set ANDROID_HOME or ANDROID_SDK_ROOT")
	}
	tc.NDK, err = resolveAndroidNDK(tc.SDK, opts.NDK)
	if err != nil {
		return tc, err
	}
	tc.NDKHost, err = resolveAndroidNDKHost(tc.NDK)
	if err != nil {
		return tc, err
	}
	tc.QtAndroid, err = resolveQtAndroidDir(root, opts.QtAndroid)
	if err != nil {
		return tc, err
	}
	tc.QtHost, err = resolveQtHostPath(root, opts.QtHost)
	if err != nil {
		return tc, err
	}
	qtCmake := filepath.Join(tc.QtAndroid, "bin", "qt-cmake")
	if runtime.GOOS == "windows" {
		qtCmake += ".bat"
	}
	if !fileExists(qtCmake) {
		return tc, fmt.Errorf("qt-cmake was not found under %s", tc.QtAndroid)
	}
	tc.QtCmake = qtCmake
	tc.JavaHome = resolveAndroidJavaHome(opts.JavaHome)
	tc.ToolsRoot = resolveToolsRoot(root, tc.QtHost, "")
	bundledCMake, bundledNinja := "", ""
	if tc.ToolsRoot != "" {
		if runtime.GOOS == "windows" {
			bundledCMake = filepath.Join(tc.ToolsRoot, "CMake_64", "bin", "cmake.exe")
		}
		bundledNinja = filepath.Join(tc.ToolsRoot, "Ninja", "ninja")
		if runtime.GOOS == "windows" {
			bundledNinja += ".exe"
		}
	}
	cmakeConfigured := opts.CMake
	if cmakeConfigured == "" {
		cmakeConfigured = os.Getenv("CMAKE")
	}
	tc.CMake, err = resolveTool(cmakeConfigured, bundledCMake, "cmake")
	if err != nil {
		return tc, err
	}
	ninjaConfigured := opts.Ninja
	if ninjaConfigured == "" {
		ninjaConfigured = os.Getenv("NINJA")
	}
	tc.Ninja, err = resolveTool(ninjaConfigured, bundledNinja, "ninja")
	if err != nil {
		return tc, err
	}
	return tc, nil
}

func resolveAndroidNDK(sdk, configured string) (string, error) {
	for _, key := range []string{"ANDROID_NDK_ROOT", "ANDROID_NDK_HOME"} {
		if configured == "" {
			configured = strings.TrimSpace(os.Getenv(key))
		}
	}
	if configured != "" {
		abs, err := filepath.Abs(configured)
		if err != nil {
			return "", err
		}
		if fileExists(filepath.Join(abs, "build", "cmake", "android.toolchain.cmake")) {
			return abs, nil
		}
		return "", fmt.Errorf("Android NDK was not found at %s", abs)
	}
	ndkRoot := filepath.Join(sdk, "ndk")
	entries, err := os.ReadDir(ndkRoot)
	if err == nil {
		var versions []string
		for _, entry := range entries {
			if entry.IsDir() && fileExists(filepath.Join(ndkRoot, entry.Name(), "build", "cmake", "android.toolchain.cmake")) {
				versions = append(versions, entry.Name())
			}
		}
		sort.Slice(versions, func(i, j int) bool {
			return compareNumericVersions(versions[i], versions[j]) > 0
		})
		if len(versions) > 0 {
			return filepath.Join(ndkRoot, versions[0]), nil
		}
	}
	return "", fmt.Errorf("Android NDK was not found under %s; install one with sdkmanager (for example ndk;26.1.10909125) or set ANDROID_NDK_ROOT", ndkRoot)
}

func resolveAndroidNDKHost(ndk string) (string, error) {
	prebuilt := filepath.Join(ndk, "toolchains", "llvm", "prebuilt")
	wanted := map[string]string{
		"windows": "windows-x86_64",
		"darwin":  "darwin-x86_64",
		"linux":   "linux-x86_64",
	}[runtime.GOOS]
	if wanted != "" {
		candidate := filepath.Join(prebuilt, wanted)
		if dirExists(candidate) {
			return candidate, nil
		}
	}
	entries, err := os.ReadDir(prebuilt)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				return filepath.Join(prebuilt, entry.Name()), nil
			}
		}
	}
	return "", fmt.Errorf("Android NDK LLVM prebuilt toolchain was not found under %s", prebuilt)
}

func resolveQtAndroidDir(root, configured string) (string, error) {
	if configured == "" {
		configured = os.Getenv("QT_ANDROID_ROOT")
	}
	if configured != "" {
		abs, err := filepath.Abs(configured)
		if err != nil {
			return "", err
		}
		if !fileExists(filepath.Join(abs, "bin", "qt-cmake")) && !fileExists(filepath.Join(abs, "bin", "qt-cmake.bat")) {
			return "", fmt.Errorf("qt-cmake was not found under QT_ANDROID_ROOT=%s", abs)
		}
		return abs, nil
	}
	if found := findVersionedKit(filepath.Join(root, ".qt"), "android_arm64_v8a", "bin/qt-cmake"); found != "" {
		return found, nil
	}
	if found := findVersionedKit(filepath.Join(root, ".qt"), "android_arm64_v8a", "bin/qt-cmake.bat"); found != "" {
		return found, nil
	}
	return "", fmt.Errorf("Qt for Android arm64 kit was not found; set QT_ANDROID_ROOT (e.g. .qt/6.8.3/android_arm64_v8a)")
}

func resolveAndroidJavaHome(configured string) string {
	if configured == "" {
		configured = strings.TrimSpace(os.Getenv("JAVA_HOME"))
	}
	if configured != "" && dirExists(configured) {
		abs, _ := filepath.Abs(configured)
		return abs
	}
	candidates := []string{
		`C:\Program Files\Android\jdk`,
		`C:\Program Files\Eclipse Adoptium`,
	}
	if javaPath, err := exec.LookPath("java"); err == nil {
		bin := filepath.Dir(javaPath)
		if strings.EqualFold(filepath.Base(bin), "bin") {
			candidates = append([]string{filepath.Dir(bin)}, candidates...)
		}
	}
	for _, candidate := range candidates {
		if dirExists(candidate) && (fileExists(filepath.Join(candidate, "bin", "java.exe")) || fileExists(filepath.Join(candidate, "bin", "java"))) {
			abs, _ := filepath.Abs(candidate)
			return abs
		}
	}
	return ""
}

func buildAndroidNativeEngines(root string, tc androidToolchain, env []string) error {
	buildDir := filepath.Join(root, "build", "native-android-arm64")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return err
	}
	toolchain := filepath.Join(tc.NDK, "build", "cmake", "android.toolchain.cmake")
	configureArgs := []string{
		"-G", "Ninja",
		"-S", filepath.Join(root, "native"),
		"-B", buildDir,
		"-DCMAKE_BUILD_TYPE=Release",
		"-DCMAKE_MAKE_PROGRAM=" + tc.Ninja,
		"-DCMAKE_TOOLCHAIN_FILE=" + toolchain,
		"-DANDROID_ABI=" + androidABI,
		"-DANDROID_PLATFORM=" + androidPlatformLevel,
		"-DANDROID_STL=c++_shared",
	}
	if err := runCmd(root, env, tc.CMake, configureArgs...); err != nil {
		return fmt.Errorf("Android native engine configure failed: %w", err)
	}
	if err := runCmd(root, env, tc.CMake, "--build", buildDir); err != nil {
		return fmt.Errorf("Android native engine build failed: %w", err)
	}
	outDir := filepath.Join(root, "build", "android-runtime", "lib", androidABI)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	for _, lib := range []struct{ sub, name string }{
		{"world-engine", "libutautts-world-engine.so"},
		{"openjtalk-engine", "libutautts-openjtalk-engine.so"},
	} {
		src := filepath.Join(buildDir, lib.sub, lib.name)
		if !fileExists(src) {
			return fmt.Errorf("Android native library was not produced: %s", src)
		}
		if err := copyFile(src, filepath.Join(outDir, lib.name)); err != nil {
			return fmt.Errorf("copying %s: %w", lib.name, err)
		}
	}
	return nil
}

func buildGoAndroidLibrary(root string, tc androidToolchain) error {
	clang := filepath.Join(tc.NDKHost, "bin", "aarch64-linux-android26-clang")
	if runtime.GOOS == "windows" {
		clang += ".cmd"
	}
	if !fileExists(clang) {
		return fmt.Errorf("Android NDK clang wrapper was not found: %s", clang)
	}
	outDir := filepath.Join(root, "build", "android-runtime", "lib", androidABI)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	goEnv := withEnv(map[string]string{
		"GOOS":        "android",
		"GOARCH":      "arm64",
		"CGO_ENABLED": "1",
		"CC":          clang,
		"CGO_CFLAGS":  "-O2",
	})
	output := filepath.Join(outDir, "libutautts_native.so")
	if err := buildGo(root, goEnv, output, "./cmd/utautts-native", "-buildmode=c-shared"); err != nil {
		return fmt.Errorf("Go Android shared library build failed: %w", err)
	}
	return nil
}

func stageAndroidRuntimeAssets(root, assetsOut string) (string, string, error) {
	assetsOut, err := filepath.Abs(assetsOut)
	if err != nil {
		return "", "", err
	}
	if err := ensureUnder(filepath.Join(root, "build"), assetsOut); err != nil {
		return "", "", err
	}
	staging := filepath.Join(assetsOut, "runtime")
	if err := resetDirUnder(filepath.Join(root, "build"), staging); err != nil {
		return "", "", err
	}
	modelFiles, err := filepath.Glob(filepath.Join(root, "models", "*.json"))
	if err != nil {
		return "", "", err
	}
	if len(modelFiles) == 0 {
		return "", "", fmt.Errorf("no prosody model JSON was found under %s", filepath.Join(root, "models"))
	}
	sort.Strings(modelFiles)
	modelDir := filepath.Join(staging, "models")
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return "", "", err
	}
	for _, src := range modelFiles {
		if err := copyFile(src, filepath.Join(modelDir, filepath.Base(src))); err != nil {
			return "", "", fmt.Errorf("copying model %s: %w", filepath.Base(src), err)
		}
	}
	if _, err := ensureOpenJTalkDictionary(filepath.Join(root, "build", "cache"), filepath.Join(staging, "runtime")); err != nil {
		return "", "", err
	}
	voiceZips, err := filepath.Glob(filepath.Join(root, "voice", "*.zip"))
	if err != nil {
		return "", "", err
	}
	if len(voiceZips) == 0 {
		return "", "", fmt.Errorf("no bundled voicebank zip was found under %s", filepath.Join(root, "voice"))
	}
	sort.Strings(voiceZips)
	for index, zipPath := range voiceZips {
		stageRel := filepath.Join("out", fmt.Sprintf("android-voice-%d-%d", os.Getpid(), index))
		stageAbs := filepath.Join(root, stageRel)
		_ = os.RemoveAll(stageAbs)
		if err := runCmd(root, nil, "go", "run", "./cmd/tools/build-voice", zipPath, stageRel); err != nil {
			_ = os.RemoveAll(stageAbs)
			return "", "", fmt.Errorf("voicebank packaging failed: %w", err)
		}
		if err := copyDir(stageAbs, filepath.Join(staging, "voice")); err != nil {
			_ = os.RemoveAll(stageAbs)
			return "", "", fmt.Errorf("copying staged voicebank: %w", err)
		}
		_ = os.RemoveAll(stageAbs)
	}
	_ = os.Remove(filepath.Join(staging, "voice", "manifest.json"))

	runtimeZip := filepath.Join(assetsOut, androidRuntimeZipName)
	runtimeID, err := createAndroidRuntimeZip(staging, runtimeZip)
	if err != nil {
		return "", "", err
	}
	return runtimeZip, runtimeID, nil
}

func createAndroidRuntimeZip(srcDir, dstZip string) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dstZip), 0o755); err != nil {
		return "", err
	}
	var files []string
	err := filepath.WalkDir(srcDir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("runtime asset must not be a symlink: %s", p)
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("runtime asset directory is empty: %s", srcDir)
	}
	sort.Strings(files)
	out, err := os.Create(dstZip)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(out)
	for _, p := range files {
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			zw.Close()
			out.Close()
			return "", err
		}
		info, err := os.Stat(p)
		if err != nil {
			zw.Close()
			out.Close()
			return "", err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			zw.Close()
			out.Close()
			return "", err
		}
		header.Name = filepath.ToSlash(rel)
		header.Method = zip.Deflate
		header.Modified = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		writer, err := zw.CreateHeader(header)
		if err != nil {
			zw.Close()
			out.Close()
			return "", err
		}
		src, err := os.Open(p)
		if err != nil {
			zw.Close()
			out.Close()
			return "", err
		}
		_, copyErr := io.Copy(writer, src)
		closeErr := src.Close()
		if copyErr != nil {
			zw.Close()
			out.Close()
			return "", copyErr
		}
		if closeErr != nil {
			zw.Close()
			out.Close()
			return "", closeErr
		}
	}
	if err := zw.Close(); err != nil {
		out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	sum, err := fileSHA256(dstZip)
	if err != nil {
		return "", err
	}
	return sum[:16], nil
}

func stageAndroidPackage(root, outDir, runtimeZip string) error {
	outDir, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	if err := ensureUnder(filepath.Join(root, "build"), outDir); err != nil {
		return err
	}
	if err := resetDirUnder(filepath.Join(root, "build"), outDir); err != nil {
		return err
	}
	templateDir := filepath.Join(root, "android")
	if !fileExists(filepath.Join(templateDir, "AndroidManifest.xml")) {
		return fmt.Errorf("Android package template was not found under %s", templateDir)
	}
	for _, name := range []string{"AndroidManifest.xml", "build.gradle", "gradle.properties", "res", "src"} {
		src := filepath.Join(templateDir, name)
		if dirExists(src) {
			err = copyDir(src, filepath.Join(outDir, name))
		} else if fileExists(src) {
			err = copyFile(src, filepath.Join(outDir, name))
		}
		if err != nil {
			return fmt.Errorf("copying Android package template %s: %w", name, err)
		}
	}
	assetsDir := filepath.Join(outDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return err
	}
	if err := copyFile(runtimeZip, filepath.Join(assetsDir, androidRuntimeZipName)); err != nil {
		return fmt.Errorf("staging runtime asset zip: %w", err)
	}
	legalDir := filepath.Join(assetsDir, "legal")
	if err := os.MkdirAll(legalDir, 0o755); err != nil {
		return err
	}
	for _, rel := range []string{"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt", "THIRD_PARTY_NOTICES-ANDROID.txt"} {
		src := filepath.Join(root, rel)
		if !fileExists(src) {
			return fmt.Errorf("legal source was not found: %s", src)
		}
		if err := copyFile(src, filepath.Join(legalDir, rel)); err != nil {
			return fmt.Errorf("staging legal file %s: %w", rel, err)
		}
	}
	for _, rel := range []string{"licenses", filepath.Join("models", "README.md"), filepath.Join("voice", "README.md"), filepath.Join("docs", "voicebank.md")} {
		src := filepath.Join(root, rel)
		if !fileExists(src) && !dirExists(src) {
			return fmt.Errorf("legal source was not found: %s", src)
		}
		if dirExists(src) {
			if err := copyDir(src, filepath.Join(legalDir, rel)); err != nil {
				return fmt.Errorf("staging legal directory %s: %w", rel, err)
			}
		} else {
			dst := filepath.Join(legalDir, rel)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := copyFile(src, dst); err != nil {
				return fmt.Errorf("staging legal file %s: %w", rel, err)
			}
		}
	}
	return nil
}

func configureAndroidQt(root string, tc androidToolchain, env []string, buildDir, packageDir, runtimeID string, release bool) error {
	runtimeLibDir := filepath.Join(root, "build", "android-runtime", "lib", androidABI)
	deploymentType, sign := "Debug", "OFF"
	if release {
		deploymentType, sign = "Release", "ON"
	}
	args := []string{
		"-G", "Ninja",
		"-S", filepath.Join(root, "qt"),
		"-B", buildDir,
		"-DCMAKE_BUILD_TYPE=Release",
		"-DCMAKE_MAKE_PROGRAM=" + tc.Ninja,
		"-DQT_HOST_PATH=" + tc.QtHost,
		"-DQT_ANDROID_DEPLOYMENT_TYPE=" + deploymentType,
		"-DQT_ANDROID_SIGN_APK=" + sign,
		"-DANDROID_SDK_ROOT=" + tc.SDK,
		"-DANDROID_NDK_ROOT=" + tc.NDK,
		"-DUTAUTTS_NATIVE_DIR=" + runtimeLibDir,
		"-DUTAUTTS_ANDROID_PACKAGE_SOURCE_DIR=" + packageDir,
		"-DUTAUTTS_ANDROID_RUNTIME_ID=" + runtimeID,
	}
	if err := runCmd(root, env, tc.QtCmake, args...); err != nil {
		return fmt.Errorf("qt-cmake configure for Android failed: %w", err)
	}
	return nil
}

func findAndroidAPK(buildDir string) (string, error) {
	candidates := []string{
		filepath.Join(buildDir, "android-build", "utautts.apk"),
		filepath.Join(buildDir, "android-build", "build", "outputs", "apk", "debug", "android-build-debug.apk"),
		filepath.Join(buildDir, "android-build", "build", "outputs", "apk", "release", "android-build-release.apk"),
	}
	for _, candidate := range candidates {
		if fileExists(candidate) {
			return candidate, nil
		}
	}
	matches, _ := filepath.Glob(filepath.Join(buildDir, "android-build", "build", "outputs", "apk", "*", "*.apk"))
	for _, match := range matches {
		if fileExists(match) {
			return match, nil
		}
	}
	return "", fmt.Errorf("Gradle finished but the APK was not found under %s/android-build", buildDir)
}

func resolveAndroidSDK() string {
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" && dirExists(value) {
			return value
		}
	}
	candidates := []string{}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "Android", "Sdk"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, "Android", "Sdk"), filepath.Join(home, "Library", "Android", "sdk"))
	}
	if runtime.GOOS == "windows" {
		candidates = append(candidates, `C:\Program Files (x86)\Android\android-sdk`, `C:\Program Files\Android\android-sdk`, `C:\Android\android-sdk`)
	}
	for _, candidate := range candidates {
		if dirExists(candidate) {
			return candidate
		}
	}
	return ""
}
