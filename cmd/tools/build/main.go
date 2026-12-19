package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type stepTiming struct {
	name    string
	seconds float64
}

type stepTimer struct {
	last    string
	started time.Time
	timings []stepTiming
}

func newStepTimer() *stepTimer {
	return &stepTimer{last: "Start", started: time.Now()}
}

func (t *stepTimer) step(name string) {
	elapsed := time.Since(t.started).Seconds()
	t.timings = append(t.timings, stepTiming{name: t.last, seconds: elapsed})
	fmt.Printf("=== %s === (+%.1fs)\n", name, elapsed)
	t.last = name
	t.started = time.Now()
}

func (t *stepTimer) printSummary() {
	t.timings = append(t.timings, stepTiming{name: t.last, seconds: time.Since(t.started).Seconds()})
	sorted := append([]stepTiming(nil), t.timings...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].seconds > sorted[j].seconds })
	total := 0.0
	fmt.Println("=== Timings ===")
	for _, item := range sorted {
		fmt.Printf("%6.1fs  %s\n", item.seconds, item.name)
		total += item.seconds
	}
	fmt.Printf("%6.1fs  Total\n", total)
}

func printUsage() {
	fmt.Print(`Usage: go run ./cmd/tools/build [command] [flags]
Without a command, builds the release for this OS (win, linux, or macos).

Release & Desktop:
  win            Build and package Windows x64 GUI and Server releases
  linux          Build and package Linux x64 GUI and Server releases (through WSL on Windows)
  both           Build win, then linux through WSL (Windows only)
  macos          Build and package macOS arm64 GUI and Server releases
  qt             Build the Windows Qt GUI package (development or release)
  native         Build native WORLD and Open JTalk engines and stage dictionary
  dev            Run the server from source with sample/ (or UTAUTTS_VOICE_DIR)

Web (WebAssembly):
  web            Build all WebAssembly components (Go, WORLD, Open JTalk, Qt)
  web-go         Build Go WASM, JS shims, ONNX Runtime Web, models, and voicebank
  web-world      Build WORLD WASM bridge (requires emsdk)
  web-openjtalk  Build Open JTalk WASM bridge and stage dictionary (requires emsdk)
  web-qt         Build Qt WebAssembly UI and assemble build/web-release (requires emsdk)
  web-serve      Serve build/web-release locally with COOP/COEP headers for testing

Android:
  android        Build native WORLD/Open JTalk, the Go engine, and release/UtauTTS-android-arm64.apk

Assets & Checks:
  models              Download and verify reference-matching models into models/reference
  dict                Download and verify the Open JTalk dictionary
  licenses            Collect third-party and Qt licenses into a package directory
  collect-go-licenses Collect Go runtime and module licenses into a package directory
  verify-go-licenses  Verify a package's licenses/Go directory matches go.mod
  model-licenses      Copy or verify model license notices from models/ and embedded safetensors
  verify-qt-sbom      Verify Qt SBOM files and reject bundled FFmpeg in a GUI package
  install-model       Validate and install a prosody model JSON into models/
  subset-icons        Regenerate qt/fonts/MaterialSymbolsOutlined-subset.ttf via fontTools
  check               Validate release metadata in internal/appinfo/appinfo.json
  check-relocations   Verify a Linux ELF binary has no COPY or TEXTREL relocations
  test-package        Smoke-test this platform's release zips in release/
  test-update         Update a previous Windows release to release/UtauTTS-win-x64.zip with its own updater
  test             Run Go tests and vet (excluding experimental out/ packages)
`)
}

func cmdDev(root string, args []string) error {
	voiceDir := os.Getenv("UTAUTTS_VOICE_DIR")
	if voiceDir == "" {
		voiceDir = filepath.Join(root, "sample")
	}
	return runCmd(root, nil, "go", append([]string{"run", "./cmd/utautts-server", "--voice-dir", voiceDir}, args...)...)
}

func hostReleaseTarget() string {
	switch runtime.GOOS {
	case "windows":
		return "win"
	case "darwin":
		return "macos"
	}
	return "linux"
}

func main() {
	cmd, args := hostReleaseTarget(), os.Args[1:]
	if len(args) > 0 {
		switch {
		case args[0] == "-h" || args[0] == "--help" || args[0] == "help":
			printUsage()
			return
		case !strings.HasPrefix(args[0], "-"):
			cmd, args = args[0], args[1:]
		}
	}
	root, err := findRepoRoot()
	if err != nil {
		fmt.Fprintf(os.Stderr, "build: %v\n", err)
		os.Exit(1)
	}
	if runtime.GOOS != "windows" {
		loadDotEnv(root)
	}
	switch cmd {
	case "check":
		err = cmdCheck(root, args)
	case "check-relocations":
		err = cmdCheckRelocations(args)
	case "test-package":
		err = cmdTestPackage(root, args)
	case "test-update":
		err = cmdTestUpdate(root, args)
	case "dev":
		err = cmdDev(root, args)
	case "licenses":
		err = cmdLicenses(root, args)
	case "collect-go-licenses":
		err = cmdCollectGoLicenses(root, args)
	case "verify-go-licenses":
		err = cmdVerifyGoLicenses(root, args)
	case "model-licenses":
		err = cmdModelLicenses(root, args)
	case "verify-qt-sbom":
		err = cmdVerifyQtSBOM(args)
	case "install-model":
		err = cmdInstallModel(root, args)
	case "subset-icons":
		err = cmdSubsetIcons(root, args)
	case "models":
		err = cmdModels(root, args)
	case "dict":
		err = cmdDict(root, args)
	case "native":
		err = cmdNative(root, args)
	case "qt":
		err = cmdQtWin(root, args)
	case "win", "windows":
		err = cmdWin(root, args)
	case "linux":
		err = cmdLinux(root, args)
	case "both":
		if err = cmdWin(root, args); err == nil {
			err = cmdLinux(root, args)
		}
	case "macos", "mac", "darwin":
		err = cmdMacOS(root, args)
	case "web":
		err = cmdWeb(root, args)
	case "web-go":
		err = cmdWebGo(root, args)
	case "web-world":
		err = cmdWebWorld(root, args)
	case "web-openjtalk":
		err = cmdWebOpenJTalk(root, args)
	case "web-qt":
		err = cmdWebQt(root, args)
	case "web-serve":
		err = cmdWebServe(root, args)
	case "android":
		err = cmdAndroid(root, args)
	case "test":
		err = cmdTest(root, args)
	default:
		fmt.Fprintf(os.Stderr, "Unknown build command: %s\n\n", cmd)
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "build %s: %v\n", cmd, err)
		os.Exit(1)
	}
}
