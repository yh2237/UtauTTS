package main

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	return makeSymlinkZip(t, files, nil)
}

func makeSymlinkZip(t *testing.T, files, symlinks map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	archive, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range symlinks {
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		header.SetMode(os.ModeSymlink | 0o777)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(target)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func symlinksSupported(t *testing.T) bool {
	t.Helper()
	return os.Symlink("target", filepath.Join(t.TempDir(), "probe")) == nil
}

func TestRunUpdatesLinuxPackageAndKeepsExecutableMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Linux package mode test")
	}
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "utautts"), "old")
	writeTestFile(t, filepath.Join(target, "voice", "bank", "oto.ini"), "voice-data")

	zipPath := filepath.Join(root, "linux-update.zip")
	archive, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	for _, item := range []struct {
		name    string
		content string
		mode    os.FileMode
	}{
		{name: "utautts", content: "new", mode: 0o755},
		{name: "README.md", content: "readme", mode: 0o644},
	} {
		header := &zip.FileHeader{Name: item.name, Method: zip.Deflate}
		header.SetMode(item.mode)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(item.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	if err := run(target, "", zipPath, false, 0, "test", []string{"voice"}, false); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(target, "utautts"))
	if err != nil || string(content) != "new" {
		t.Fatalf("updated GUI = %q, %v", content, err)
	}
	info, err := os.Stat(filepath.Join(target, "utautts"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("updated GUI is not executable: %v", info.Mode().Perm())
	}
	voice, err := os.ReadFile(filepath.Join(target, "voice", "bank", "oto.ini"))
	if err != nil || string(voice) != "voice-data" {
		t.Fatalf("voice data was not preserved: %q, %v", voice, err)
	}
}

func TestExtractZipRejectsPathTraversal(t *testing.T) {
	zipPath := makeZip(t, map[string]string{
		"../escape.txt": "boom",
	})
	if err := extractZip(zipPath, filepath.Join(t.TempDir(), "stage")); err == nil {
		t.Fatal("expected path traversal rejection")
	}
}

func TestExtractZipRejectsEscapingSymlinkTargets(t *testing.T) {
	for _, test := range []struct{ name, entry, target string }{
		{"parent", "link", "../escape.txt"},
		{"nested parent", "dir/link", "../../escape.txt"},
		{"absolute unix", "link", "/etc/passwd"},
		{"absolute windows", "link", `C:\Windows\win.ini`},
		{"empty", "link", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			zipPath := makeSymlinkZip(t, nil, map[string]string{test.entry: test.target})
			dest := filepath.Join(t.TempDir(), "stage")
			if err := extractZip(zipPath, dest); err == nil {
				t.Fatal("expected escaping symlink target to be rejected")
			}
			if _, err := os.Lstat(filepath.Join(dest, filepath.FromSlash(test.entry))); !os.IsNotExist(err) {
				t.Fatalf("rejected symlink was created: %v", err)
			}
		})
	}
}

func TestExtractZipCreatesSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" && !symlinksSupported(t) {
		t.Skip("symlink creation is not permitted on this Windows configuration")
	}
	zipPath := makeSymlinkZip(t,
		map[string]string{"dir/target.txt": "payload", "target.txt": "root-payload"},
		map[string]string{"dir/link.txt": "target.txt", "dir/sub/up.txt": "../../target.txt"},
	)
	dest := filepath.Join(t.TempDir(), "stage")
	if err := os.MkdirAll(filepath.Join(dest, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest, "dir", "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := extractZip(zipPath, dest); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, target, content string }{
		{"dir/link.txt", "target.txt", "payload"},
		{"dir/sub/up.txt", "../../target.txt", "root-payload"},
	} {
		linkPath := filepath.Join(dest, filepath.FromSlash(test.name))
		info, err := os.Lstat(linkPath)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s was not created as a symlink: info=%v err=%v", test.name, info, err)
		}
		target, err := os.Readlink(linkPath)
		if err != nil || filepath.ToSlash(target) != test.target {
			t.Fatalf("%s target = %q, err=%v, want %q", test.name, target, err, test.target)
		}
		content, err := os.ReadFile(linkPath)
		if err != nil || string(content) != test.content {
			t.Fatalf("%s content = %q, err=%v, want %q", test.name, content, err, test.content)
		}
	}
	if content, err := os.ReadFile(outside); err != nil || string(content) != "keep" {
		t.Fatalf("outside file changed: %q, %v", content, err)
	}
}

func TestLinkTreePreservesSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" && !symlinksSupported(t) {
		t.Skip("symlink creation is not permitted on this Windows configuration")
	}
	source := filepath.Join(t.TempDir(), "voice")
	destination := filepath.Join(t.TempDir(), "stage", "voice")
	writeTestFile(t, filepath.Join(source, "oto.ini"), "voice-data")
	if err := os.Symlink("oto.ini", filepath.Join(source, "alias.ini")); err != nil {
		t.Fatal(err)
	}
	if err := linkTree(source, destination); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(destination, "alias.ini")
	info, err := os.Lstat(linkPath)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink was not preserved: info=%v err=%v", info, err)
	}
	if target, err := os.Readlink(linkPath); err != nil || target != "oto.ini" {
		t.Fatalf("symlink target = %q, err=%v", target, err)
	}
}

func TestRunUpdatesMacOSPackage(t *testing.T) {
	const executable = "utautts.app/Contents/MacOS/utautts"
	target := filepath.Join(t.TempDir(), "UtauTTS")
	writeTestFile(t, filepath.Join(target, filepath.FromSlash(executable)), "old")
	writeTestFile(t, filepath.Join(target, "voice", "bank", "oto.ini"), "voice-data")
	files := map[string]string{executable: "new", "README.md": "readme"}

	server := serveZip(t, makeZip(t, files))
	if err := prepareDelta(server.Client(), target, server.URL+"/download", []string{"voice"}, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	if err := run(target, "", "", true, 0, "test", []string{"voice"}, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{executable: "new", "voice/bank/oto.ini": "voice-data"} {
		data, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", name, data, err, want)
		}
	}
	if got := packageExecutable(target); got != filepath.Join(target, filepath.FromSlash(executable)) {
		t.Errorf("relaunch target = %q", got)
	}
}

func TestRunKeepsBackupThatCouldNotBeRestored(t *testing.T) {
	target := filepath.Join(t.TempDir(), "UtauTTS")
	old := target + ".old"
	writeTestFile(t, filepath.Join(target, "utautts.exe"), "old")
	writeTestFile(t, filepath.Join(old, "voice", "bank", "oto.ini"), "user-voice")
	if err := keepBackup(old); err == nil {
		t.Fatal("the kept backup was not reported")
	}
	zipPath := makeZip(t, map[string]string{"utautts.exe": "new"})
	if err := run(target, "", zipPath, false, 0, "test", nil, false); err == nil {
		t.Fatal("expected the update to refuse the kept backup")
	}
	if data, err := os.ReadFile(filepath.Join(old, "voice", "bank", "oto.ini")); err != nil || string(data) != "user-voice" {
		t.Fatalf("backup = %q, %v", data, err)
	}
}

func TestNormalizeStageRejectsUnknownLayout(t *testing.T) {
	stage := filepath.Join(t.TempDir(), "stage")
	writeTestFile(t, filepath.Join(stage, "random.txt"), "junk")
	if err := normalizeStage(stage); err == nil {
		t.Fatal("expected unknown layout to be rejected")
	}
}

func TestRunSwapsPackagePreservingVoice(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	writeTestFile(t, filepath.Join(target, "utautts.exe"), "old-launcher")
	writeTestFile(t, filepath.Join(target, "voice", "bank-a", "oto.ini"), "voice-data")
	writeTestFile(t, filepath.Join(target, "Dependencies", "custom.bin"), "custom-dependency")

	zipPath := filepath.Join(root, "update.zip")
	archive, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	for _, entry := range []struct{ name, content string }{
		{"utautts.exe", "new-launcher"},
		{"app/utautts-gui.exe", "new-gui"},
		{"app/qml", ""},
		{"app/qml/Main.qml", "new-main"},
		{"models/prosody.json", "new-model"},
		{"voice/bundle/oto.ini", "bundled-voice"},
		{"Dependencies/bundled.bin", "bundled-dependency"},
	} {
		file, err := writer.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(entry.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	if err := run(target, "", zipPath, false, 0, "v0.0.6", []string{"voice", "Dependencies"}, false); err != nil {
		t.Fatalf("run failed: %v", err)
	}
	for _, path := range []string{"utautts.exe", "app/utautts-gui.exe", "app/qml/Main.qml", "models/prosody.json"} {
		if _, err := os.Stat(filepath.Join(target, path)); err != nil {
			t.Errorf("new install missing %s: %v", path, err)
		}
	}
	if content, err := os.ReadFile(filepath.Join(target, "voice", "bank-a", "oto.ini")); err != nil || string(content) != "voice-data" {
		t.Errorf("user voice data was not preserved: %q, %v", content, err)
	}
	if content, err := os.ReadFile(filepath.Join(target, "voice", "bundle", "oto.ini")); err != nil || string(content) != "bundled-voice" {
		t.Errorf("new bundled voice was lost: %q, %v", content, err)
	}
	for path, want := range map[string]string{
		"Dependencies/custom.bin":  "custom-dependency",
		"Dependencies/bundled.bin": "bundled-dependency",
	} {
		data, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(path)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", path, data, err, want)
		}
	}
	if _, err := os.Stat(target + ".stage"); !os.IsNotExist(err) {
		t.Error("staging directory should be removed after a successful update")
	}
	if _, err := os.Stat(target + ".old"); runtime.GOOS == "windows" && err != nil {
		t.Errorf("Windows launcher backup should remain until relaunch: %v", err)
	} else if runtime.GOOS != "windows" && !os.IsNotExist(err) {
		t.Errorf("backup directory should be removed after a successful update: %v", err)
	}
	if _, err := os.Stat(zipPath); err != nil {
		t.Errorf("caller-owned local archive should be retained: %v", err)
	}
}

func TestRunUpdatesBundledModelsAndPreservesUserModels(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	writeTestFile(t, filepath.Join(target, "models", "bundled-v1.json"), "old-bundled")
	writeTestFile(t, filepath.Join(target, "models", "README.md"), "old-readme")
	writeTestFile(t, filepath.Join(target, "models", "user-v1.json"), "user-model")
	writeTestFile(t, filepath.Join(target, "models", "custom", "nested.json"), "nested-user-model")

	zipPath := makeZip(t, map[string]string{
		"app/utautts-gui.exe":    "new-gui",
		"models/bundled-v1.json": "new-bundled",
		"models/README.md":       "new-readme",
	})
	// 既定のpreserve指定だけでなく、モデルを明示しない旧来の指定でもユーザーモデルを守る。
	preserve := []string{"voice", "resamplers", "wavtools", "Dependencies", "config.ini"}
	if err := run(target, "", zipPath, false, 0, "test", preserve, false); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"models/bundled-v1.json":    "new-bundled",
		"models/README.md":          "new-readme",
		"models/user-v1.json":       "user-model",
		"models/custom/nested.json": "nested-user-model",
	} {
		data, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(path)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", path, data, err, want)
		}
	}
}

func TestPreservePathModelsMergesWithoutOverwritingBundledModels(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	stage := filepath.Join(root, "stage")
	writeTestFile(t, filepath.Join(target, "models", "bundled.safetensors"), "old-bundled")
	writeTestFile(t, filepath.Join(target, "models", "user.safetensors"), "user-model")
	writeTestFile(t, filepath.Join(stage, "models", "bundled.safetensors"), "new-bundled")
	if err := preservePath(target, stage, "models"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"models/bundled.safetensors": "new-bundled",
		"models/user.safetensors":    "user-model",
	} {
		data, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(path)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", path, data, err, want)
		}
	}
}

func TestRunWorksWhenCWDInsideTarget(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	writeTestFile(t, filepath.Join(target, "voice", "bank", "oto.ini"), "voice-data")

	zipPath := makeZip(t, map[string]string{
		"utautts.exe":         "new-launcher",
		"app/utautts-gui.exe": "new-gui",
		"app/qml/Main.qml":    "new-main",
	})
	t.Chdir(target)
	if err := run(target, "", zipPath, false, 0, "v0.0.6", []string{"voice"}, false); err != nil {
		t.Fatalf("run failed while the working directory is inside the target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "app", "qml", "Main.qml")); err != nil {
		t.Errorf("new install missing app/qml/Main.qml: %v", err)
	}
	if content, err := os.ReadFile(filepath.Join(target, "voice", "bank", "oto.ini")); err != nil || string(content) != "voice-data" {
		t.Errorf("user voice data was not preserved: %q, %v", content, err)
	}
}

func TestRunPreservesPortableConfig(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	writeTestFile(t, filepath.Join(target, "config.ini"), "portable-settings")

	zipPath := makeZip(t, map[string]string{
		"UtauTTS/app/utautts-gui.exe": "new-gui",
		"UtauTTS/config.ini":          "package-default",
	})
	if err := run(target, "", zipPath, false, 0, "test", []string{"config.ini"}, false); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"config.ini":          "portable-settings",
		"app/utautts-gui.exe": "new-gui",
	} {
		data, err := os.ReadFile(filepath.Join(target, filepath.FromSlash(path)))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", path, data, err, want)
		}
	}
}

func TestRunDeletesApplicationOwnedLocalArchive(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	zipPath := makeZip(t, map[string]string{"app/utautts-gui.exe": "new-gui"})
	if err := run(target, "", zipPath, false, 0, "test", nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(zipPath); !os.IsNotExist(err) {
		t.Fatalf("application-owned archive was not deleted: %v", err)
	}
}

func TestRunPreserveFailureDoesNotReplaceInstall(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	zipPath := makeZip(t, map[string]string{"app/utautts-gui.exe": "new-gui"})
	if err := run(target, "", zipPath, false, 0, "test", []string{`..\outside`}, false); err == nil {
		t.Fatal("expected preservation failure")
	}
	content, err := os.ReadFile(filepath.Join(target, "app", "utautts-gui.exe"))
	if err != nil || string(content) != "old-gui" {
		t.Fatalf("current install changed after preservation failure: %q, %v", content, err)
	}
}

func TestNormalizeStageRejectsEscapingSymlinkAfterUnwrap(t *testing.T) {
	if !symlinksSupported(t) {
		t.Skip("symlinks are not supported")
	}
	zipPath := makeSymlinkZip(t,
		map[string]string{
			"UtauTTS/utautts.exe":         "exe",
			"UtauTTS/app/utautts-gui.exe": "gui",
		},
		map[string]string{
			"UtauTTS/escape": "../outside",
		},
	)
	stage := filepath.Join(t.TempDir(), "stage")
	if err := extractZip(zipPath, stage); err != nil {
		t.Fatalf("extractZip failed unexpectedly: %v", err)
	}
	if err := normalizeStage(stage); err == nil {
		t.Fatal("expected normalizeStage to reject escaping symlink after unwrap")
	}
}

func TestRunCleansStageAndDownloadedZipOnFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not a valid zip"))
	}))
	defer server.Close()

	root := t.TempDir()
	target := filepath.Join(root, "UtauTTS")
	writeTestFile(t, filepath.Join(target, "app", "utautts-gui.exe"), "old-gui")
	version := "test-cleanup-failure"
	expectedZip := filepath.Join(os.TempDir(), "utautts-update-"+sanitizeToken(version)+".zip")
	_ = os.Remove(expectedZip)

	if err := run(target, server.URL, "", false, 0, version, nil, false); err == nil {
		t.Fatal("expected error for corrupt zip")
	}
	if _, err := os.Stat(target + ".stage"); !os.IsNotExist(err) {
		t.Fatalf("stage directory was left behind: %v", err)
	}
	if _, err := os.Stat(expectedZip); !os.IsNotExist(err) {
		t.Fatalf("downloaded temp zip was left behind: %v", err)
	}
}

func TestDownloadRemovesPartialFileOnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		_, _ = w.Write([]byte("partial"))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		if hijacker, ok := w.(http.Hijacker); ok {
			if conn, _, err := hijacker.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
	}))
	defer server.Close()

	dest := filepath.Join(t.TempDir(), "partial.zip")
	if err := download(server.URL, dest); err == nil {
		t.Fatal("expected download error on truncated body")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("partial download was left behind: %v", err)
	}
}
