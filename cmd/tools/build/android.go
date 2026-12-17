package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var androidAppFiles = []string{
	"index.html", "engine-loader.js", "engine-worker.js", "asset-paths.js", "bootstrap.js",
	"utautts.js", "utautts.wasm", "qtloader.js", "config.js",
}

var androidEngineFiles = []string{
	"utautts.wasm", "wasm_exec.js", "fs-shim.js", "openjtalk-bridge.js", "world-bridge.js",
	"reference-inference.js",
}

var androidEngineDirs = []string{"models", "openjtalk", "world", "voice"}

func cmdAndroid(root string, args []string) error {
	fs := flag.NewFlagSet("android", flag.ContinueOnError)
	skipGradle := fs.Bool("skip-gradle", false, "stage APK assets only")
	task := fs.String("task", "assembleDebug", "Gradle tasks to run")
	webRelease := fs.String("web-release", filepath.Join(root, "build", "web-release"), "assembled web UI directory")
	webDist := fs.String("web-dist", filepath.Join(root, "web", "dist"), "Go/WORLD/Open JTalk WASM directory")
	assetsDir := fs.String("assets-out", filepath.Join(root, "build", "android-assets"), "staged Android assets directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if err := stageAndroidAssets(root, *webRelease, *webDist, *assetsDir); err != nil {
		return err
	}
	if *skipGradle {
		return nil
	}

	androidDir := filepath.Join(root, "android")
	wrapper := filepath.Join(androidDir, "gradlew")
	if runtime.GOOS == "windows" {
		wrapper += ".bat"
	}
	if !fileExists(wrapper) {
		return fmt.Errorf("Gradle wrapper was not found: %s", wrapper)
	}

	envMap := map[string]string{}
	if sdk := resolveAndroidSDK(); sdk != "" {
		envMap["ANDROID_HOME"] = sdk
		envMap["ANDROID_SDK_ROOT"] = sdk
	} else if !fileExists(filepath.Join(androidDir, "local.properties")) {
		return fmt.Errorf("Android SDK was not found; set ANDROID_HOME or ANDROID_SDK_ROOT (or create android/local.properties)")
	}
	if javaHome := resolveJavaHome(); javaHome != "" {
		envMap["JAVA_HOME"] = javaHome
	}
	env := withEnv(envMap)

	gradleArgs := append(strings.Fields(*task), "--no-daemon")
	var err error
	if runtime.GOOS == "windows" {
		args := append([]string{"/c", wrapper}, gradleArgs...)
		err = runCmd(androidDir, env, "cmd.exe", args...)
	} else {
		args := append([]string{}, gradleArgs...)
		err = runCmd(androidDir, env, wrapper, args...)
	}
	if err != nil {
		return fmt.Errorf("Gradle %s failed: %w", strings.Join(strings.Fields(*task), " "), err)
	}

	if strings.Contains(*task, "assembleDebug") {
		apk := filepath.Join(androidDir, "app", "build", "outputs", "apk", "debug", "app-debug.apk")
		if !fileExists(apk) {
			return fmt.Errorf("Gradle finished but the APK was not found: %s", apk)
		}
		info, _ := os.Stat(apk)
		fmt.Printf("Built %s (%.1f MiB)\n", apk, float64(info.Size())/(1024*1024))
	}
	return nil
}

func stageAndroidAssets(root, webRelease, webDist, assetsOut string) error {
	if !fileExists(filepath.Join(webRelease, "index.html")) {
		return fmt.Errorf("web UI is not built: %s/index.html was not found (run `go run ./cmd/tools/build web` first)", webRelease)
	}
	if !fileExists(filepath.Join(webDist, "utautts.wasm")) || !fileExists(filepath.Join(webDist, "models", "manifest.json")) {
		return fmt.Errorf("engine WASM is not built under %s (run `go run ./cmd/tools/build web` first)", webDist)
	}
	if !fileExists(filepath.Join(webDist, "voice", "manifest.json")) {
		return fmt.Errorf("bundled voicebank manifest was not found under %s/voice", webDist)
	}
	if !fileExists(filepath.Join(webDist, "openjtalk", "dict-manifest.json")) || !dirExists(filepath.Join(webDist, "openjtalk", "dict")) {
		return fmt.Errorf("Open JTalk dictionary is missing under %s/openjtalk (run `go run ./cmd/tools/build dict` and rebuild web-openjtalk)", webDist)
	}

	base, err := filepath.Abs(assetsOut)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(base); err != nil {
		return err
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}

	site := filepath.Join(base, "site")
	for _, name := range androidAppFiles {
		src := filepath.Join(webRelease, name)
		if !fileExists(src) {
			return fmt.Errorf("web UI file was not found: %s", src)
		}
		if err := copyFile(src, filepath.Join(site, name)); err != nil {
			return err
		}
	}
	dist := filepath.Join(site, "web", "dist")
	for _, name := range androidEngineFiles {
		src := filepath.Join(webDist, name)
		if !fileExists(src) {
			return fmt.Errorf("engine file was not found: %s", src)
		}
		if err := copyFile(src, filepath.Join(dist, name)); err != nil {
			return err
		}
	}
	for _, dir := range androidEngineDirs {
		src := filepath.Join(webDist, dir)
		if !dirExists(src) {
			return fmt.Errorf("engine directory was not found: %s", src)
		}
		if err := copyDir(src, filepath.Join(dist, dir)); err != nil {
			return fmt.Errorf("copying %s: %w", dir, err)
		}
	}

	legal := filepath.Join(base, "legal")
	for _, rel := range []string{"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt", "THIRD_PARTY_NOTICES-ANDROID.txt"} {
		src := filepath.Join(root, rel)
		if err := copyFile(src, filepath.Join(legal, rel)); err != nil {
			return fmt.Errorf("legal file %s: %w", rel, err)
		}
	}
	for _, rel := range []string{"licenses", filepath.Join("models", "README.md"), filepath.Join("voice", "README.md")} {
		src := filepath.Join(root, rel)
		if !fileExists(src) && !dirExists(src) {
			return fmt.Errorf("legal source was not found: %s", src)
		}
		if err := copyDir(src, filepath.Join(legal, rel)); err != nil {
			return fmt.Errorf("copying legal source %s: %w", rel, err)
		}
	}

	fmt.Printf("Staged Android assets in %s\n", base)
	return nil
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

func resolveJavaHome() string {
	if value := strings.TrimSpace(os.Getenv("JAVA_HOME")); value != "" && dirExists(value) {
		return value
	}
	return ""
}
