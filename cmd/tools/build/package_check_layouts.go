package main

import (
	"bytes"
	"debug/elf"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func windowsPackageLayout() packageLayout {
	guiAbsent := []string{"app/translations", "app/opengl32sw.dll", "app/dxcompiler.dll", "app/dxil.dll", "app/D3Dcompiler_47.dll"}
	for _, dll := range qtUnusedWinStyleDLLs {
		guiAbsent = append(guiAbsent, "app/"+dll)
	}
	return packageLayout{
		name:         "Windows",
		guiZip:       "UtauTTS-win-x64.zip",
		serverZip:    "UtauTTS-Server-win-x64.zip",
		exe:          ".exe",
		lib:          ".dll",
		guiBinary:    "app/utautts-gui.exe",
		guiNotice:    "THIRD_PARTY_NOTICES-WINDOWS-GUI.txt",
		qmlDir:       "app/qml",
		prunedQtDirs: []string{"app"},
		guiRequired: []string{
			"licenses/Qt/FFmpeg-OPTIONAL.txt",
			"licenses/MinGW/gcc-COPYING",
			"licenses/MinGW/gcc-COPYING.LIB",
			"licenses/MinGW/gcc-COPYING.RUNTIME",
			"licenses/MinGW/mingw-w64-COPYING",
			"licenses/MinGW/mingw-w64-COPYING.MinGW-w64-runtime.txt",
			"licenses/MinGW/mingw-w64-COPYING.MinGW-w64.txt",
			"licenses/MinGW/winpthreads-COPYING",
		},
		guiAbsent: guiAbsent,
		utf8Names: true,
		check:     checkWindowsDebugFiles,
	}
}

func linuxPackageLayout() packageLayout {
	return packageLayout{
		name:         "Linux",
		guiZip:       "UtauTTS-linux-x64.zip",
		serverZip:    "UtauTTS-Server-linux-x64.zip",
		lib:          ".so",
		guiBinary:    "utautts",
		guiNotice:    "THIRD_PARTY_NOTICES-LINUX-GUI.txt",
		qmlDir:       "qml",
		prunedQtDirs: []string{"plugins", "qml"},
		selfTestEnv:  []string{"QT_QPA_PLATFORM=offscreen", "QT_QUICK_BACKEND=software"},
		guiRequired: []string{
			"libutautts_native.so",
			"licenses/ICU/LICENSE.txt",
			"lib/libQt6Core.so.6",
			"lib/libQt6Quick.so.6",
			"lib/libQt6Multimedia.so.6",
			"plugins/platforms/libqxcb.so",
			"plugins/platforms/libqwayland-egl.so",
			"plugins/platforms/libqoffscreen.so",
			"qml/QtQuick/Controls/Fusion/qmldir",
		},
		guiAbsent:    []string{"licenses/Qt/FFmpeg-OPTIONAL.txt", "plugins/multimedia"},
		serverAbsent: []string{"lib"},
		utf8Names:    true,
		noSymlinks:   true,
		skipSelfTest: linuxSelfTestSkipReason,
		check:        checkLinuxPackage,
	}
}

func macOSPackageLayout() packageLayout {
	return packageLayout{
		name:         "macOS",
		guiZip:       "UtauTTS-mac-arm64.zip",
		serverZip:    "UtauTTS-Server-mac-arm64.zip",
		lib:          ".dylib",
		guiBinary:    "UtauTTS.app/Contents/MacOS/utautts",
		guiNotice:    "THIRD_PARTY_NOTICES-MACOS-GUI.txt",
		qmlDir:       "UtauTTS.app/Contents/Resources/qml",
		prunedQtDirs: []string{"UtauTTS.app"},
		selfTestEnv:  []string{"QT_QPA_PLATFORM=cocoa", "QT_QUICK_BACKEND=software"},
		guiRequired: []string{
			"UtauTTS.app/Contents/Frameworks/libutautts_native.dylib",
			"licenses/Qt/FFmpeg-OPTIONAL.txt",
		},
		check: checkMacOSAppBundle,
	}
}

func checkWindowsDebugFiles(t *packageCheck) error {
	for _, pkg := range []string{t.guiRoot, t.serverRoot} {
		err := filepath.WalkDir(pkg, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if p == filepath.Join(pkg, "licenses") {
					return filepath.SkipDir
				}
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".pdb", ".lib", ".exp":
				return fmt.Errorf("release package contains debug/development files: %s", p)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func checkMacOSAppBundle(t *packageCheck) error {
	return filepath.WalkDir(filepath.Join(t.guiRoot, "UtauTTS.app", "Contents"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return err
		}
		lower := strings.ToLower(d.Name())
		if lower == "qtsvg.framework" || lower == "qtsvgwidgets.framework" {
			return fmt.Errorf("macOS app bundle contains an unused Qt SVG framework: %s", p)
		}
		if d.Name() == "translations" && filepath.Base(filepath.Dir(p)) == "Resources" {
			return fmt.Errorf("macOS app bundle contains Qt standard translations: %s", p)
		}
		return nil
	})
}

func checkLinuxPackage(t *packageCheck) error {
	fonts, err := exec.Command("fc-list", ":lang=ja").Output()
	if err != nil || len(bytes.TrimSpace(fonts)) == 0 {
		return fmt.Errorf("a Japanese font is required; install fonts-noto-cjk")
	}
	if err := checkLinuxRelocations(filepath.Join(t.guiRoot, "utautts")); err != nil {
		return err
	}
	notice, err := os.ReadFile(filepath.Join(t.guiRoot, "THIRD_PARTY_NOTICES.txt"))
	if err != nil {
		return err
	}
	if !bytes.Contains(notice, []byte("Linux GUI addendum")) {
		return fmt.Errorf("Linux GUI Qt notice is missing from the package notice")
	}
	if icu, _ := filepath.Glob(filepath.Join(t.guiRoot, "lib", "libicuuc.so.*")); len(icu) == 0 {
		return fmt.Errorf("ICU libraries are missing from lib/")
	}
	if err := checkLinuxELFFiles(t.guiRoot); err != nil {
		return err
	}
	return checkLinuxStartup(t)
}

func checkLinuxELFFiles(guiRoot string) error {
	binary := filepath.Join(guiRoot, "utautts")
	runpath, err := elfDynStrings(binary, elf.DT_RUNPATH)
	if err != nil {
		return err
	}
	if got := strings.Join(runpath, ":"); got != "$ORIGIN:$ORIGIN/lib" {
		return fmt.Errorf("unexpected GUI RUNPATH: %s", got)
	}
	files := []string{binary}
	for _, dir := range []string{"lib", "plugins", "qml"} {
		err := filepath.WalkDir(filepath.Join(guiRoot, dir), func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.Contains(d.Name(), ".so") {
				files = append(files, p)
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	libDir := filepath.Join(guiRoot, "lib") + string(filepath.Separator)
	for _, file := range files {
		for _, tag := range []elf.DynTag{elf.DT_RUNPATH, elf.DT_RPATH} {
			values, err := elfDynStrings(file, tag)
			if err != nil {
				return err
			}
			for part := range strings.SplitSeq(strings.Join(values, ":"), ":") {
				if strings.HasPrefix(part, "/") {
					return fmt.Errorf("RUNPATH points outside the package: %s", file)
				}
			}
		}
		out, err := exec.Command("ldd", file).CombinedOutput()
		if err != nil || bytes.Contains(out, []byte("not found")) {
			return fmt.Errorf("unresolved shared-library dependencies: %s\n%s", file, out)
		}
		for line := range strings.SplitSeq(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 3 || fields[1] != "=>" || !(strings.HasPrefix(fields[0], "libQt6") || strings.HasPrefix(fields[0], "libicu")) {
				continue
			}
			resolved := fields[2]
			if real, err := filepath.EvalSymlinks(resolved); err == nil {
				resolved = real
			}
			if !strings.HasPrefix(resolved, libDir) {
				return fmt.Errorf("Qt or ICU is resolved outside the package: %s\n%s", file, out)
			}
		}
	}
	return nil
}

func elfDynStrings(path string, tag elf.DynTag) ([]string, error) {
	f, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.DynString(tag)
}

var linuxQtLoadPattern = regexp.MustCompile(`libQt6|libicu|/plugins/|/qml/`)

func checkLinuxStartup(t *packageCheck) error {
	prefix := filepath.Join(t.workDir, "gui-ld")
	env := append(append([]string{}, t.env...), "LD_DEBUG=libs", "LD_DEBUG_OUTPUT="+prefix, "QT_QPA_PLATFORM=offscreen", "QT_QUICK_BACKEND=software")
	if out, err := runPackageCommand(t.guiRoot, env, time.Minute, filepath.Join(t.guiRoot, "utautts"), "--startup-check"); err != nil {
		return fmt.Errorf("packaged Linux GUI failed the startup check: %w\n%s", err, outputTail(out))
	}
	logs, _ := filepath.Glob(prefix + ".*")
	loaded := map[string]bool{}
	for _, log := range logs {
		data, err := os.ReadFile(log)
		if err != nil {
			return err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			if strings.Contains(line, "calling init: ") {
				fields := strings.Fields(line)
				loaded[fields[len(fields)-1]] = true
			}
		}
	}
	if !loaded[filepath.Join(t.guiRoot, "plugins", "platforms", "libqoffscreen.so")] {
		return fmt.Errorf("the GUI did not load the bundled Qt platform plugin")
	}
	for lib := range loaded {
		if linuxQtLoadPattern.MatchString(lib) && !strings.HasPrefix(lib, t.guiRoot+string(filepath.Separator)) {
			return fmt.Errorf("Qt was loaded from outside the package: %s", lib)
		}
	}
	return nil
}

func linuxSelfTestSkipReason() string {
	if os.Getenv("UTAUTTS_REQUIRE_GUI_SELF_TEST") == "1" || hasLinuxAudioService() {
		return ""
	}
	return "no PipeWire/PulseAudio session was detected"
}

func hasLinuxAudioService() bool {
	_, pactlErr := exec.LookPath("pactl")
	if pactlErr == nil {
		if _, err := runPackageCommand("", os.Environ(), 5*time.Second, "pactl", "info"); err == nil {
			return true
		}
	}
	_, pwErr := exec.LookPath("pw-cli")
	if pwErr == nil {
		if _, err := runPackageCommand("", os.Environ(), 5*time.Second, "pw-cli", "info", "0"); err == nil {
			return true
		}
	}
	if pactlErr == nil || pwErr == nil {
		return false
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	for _, socket := range []string{"pipewire-0", "pulse/native"} {
		if info, err := os.Stat(filepath.Join(dir, socket)); err == nil && info.Mode()&fs.ModeSocket != 0 {
			return true
		}
	}
	return false
}
