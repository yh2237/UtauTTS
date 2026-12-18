package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeAndroidFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCreateAndroidRuntimeZip(t *testing.T) {
	root := t.TempDir()
	runtimeDir := filepath.Join(root, "runtime")
	writeAndroidFixtureFile(t, filepath.Join(runtimeDir, "models", "frame-intonation-tcn-v12.json"), "{}")
	writeAndroidFixtureFile(t, filepath.Join(runtimeDir, "runtime", "open_jtalk_dic_utf_8-1.11", "sys.dic"), "dic")
	writeAndroidFixtureFile(t, filepath.Join(runtimeDir, "voice", "足立レイver3.5.0", "oto.ini"), "oto")
	zipPath := filepath.Join(root, "out", "utautts-runtime.zip")
	id, err := createAndroidRuntimeZip(runtimeDir, zipPath)
	if err != nil {
		t.Fatalf("createAndroidRuntimeZip: %v", err)
	}
	if len(id) != 16 {
		t.Fatalf("runtime id length = %d, want 16", len(id))
	}
	secondZip := filepath.Join(root, "out2", "utautts-runtime.zip")
	secondID, err := createAndroidRuntimeZip(runtimeDir, secondZip)
	if err != nil {
		t.Fatalf("second createAndroidRuntimeZip: %v", err)
	}
	if secondID != id {
		t.Fatalf("runtime id is not deterministic: %s != %s", secondID, id)
	}
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open runtime zip: %v", err)
	}
	defer archive.Close()
	wanted := map[string]bool{
		"models/frame-intonation-tcn-v12.json":      false,
		"runtime/open_jtalk_dic_utf_8-1.11/sys.dic": false,
		"voice/足立レイver3.5.0/oto.ini":                false,
	}
	for _, file := range archive.File {
		if _, ok := wanted[file.Name]; ok {
			wanted[file.Name] = true
		}
	}
	for name, found := range wanted {
		if !found {
			t.Errorf("runtime zip is missing %s", name)
		}
	}
}

func TestStageAndroidPackageCopiesTemplateAssetsAndLegal(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{
		"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt", "THIRD_PARTY_NOTICES-ANDROID.txt",
		"licenses/APACHE-2.0.txt", "licenses/Qt/LGPL-3.0.txt",
		"models/README.md", "voice/README.md", "docs/voicebank.md",
		"android/AndroidManifest.xml", "android/res/values/strings.xml",
		"android/src/contact/yh/utautts/MainActivity.java",
	} {
		writeAndroidFixtureFile(t, filepath.Join(root, filepath.FromSlash(rel)), "fixture "+rel)
	}
	runtimeZip := filepath.Join(root, "build", "android-assets", androidRuntimeZipName)
	writeAndroidFixtureFile(t, runtimeZip, "zip")
	out := filepath.Join(root, "build", "android-package")
	if err := stageAndroidPackage(root, out, runtimeZip); err != nil {
		t.Fatalf("stageAndroidPackage: %v", err)
	}
	for _, rel := range []string{
		"AndroidManifest.xml",
		"res/values/strings.xml",
		"src/contact/yh/utautts/MainActivity.java",
		"assets/" + androidRuntimeZipName,
		"assets/legal/LICENSE",
		"assets/legal/THIRD_PARTY_NOTICES-ANDROID.txt",
		"assets/legal/licenses/APACHE-2.0.txt",
		"assets/legal/licenses/Qt/LGPL-3.0.txt",
		"assets/legal/models/README.md",
		"assets/legal/voice/README.md",
		"assets/legal/docs/voicebank.md",
	} {
		if !fileExists(filepath.Join(out, filepath.FromSlash(rel))) {
			t.Errorf("staged Android package file is missing: %s", rel)
		}
	}
}

func TestStageAndroidPackageRejectsMissingTemplate(t *testing.T) {
	root := t.TempDir()
	runtimeZip := filepath.Join(root, "build", "runtime.zip")
	writeAndroidFixtureFile(t, runtimeZip, "zip")
	if err := stageAndroidPackage(root, filepath.Join(root, "build", "package"), runtimeZip); err == nil {
		t.Fatal("expected an error when AndroidManifest.xml is missing")
	}
}

func TestResolveAndroidNDKUsesHighestInstalledVersion(t *testing.T) {
	sdk := t.TempDir()
	for _, version := range []string{"26.1.10909125", "27.0.12077973"} {
		writeAndroidFixtureFile(t, filepath.Join(sdk, "ndk", version, "build", "cmake", "android.toolchain.cmake"), "toolchain")
	}
	t.Setenv("ANDROID_NDK_ROOT", "")
	t.Setenv("ANDROID_NDK_HOME", "")
	got, err := resolveAndroidNDK(sdk, "")
	if err != nil {
		t.Fatalf("resolveAndroidNDK: %v", err)
	}
	want := filepath.Join(sdk, "ndk", "27.0.12077973")
	if filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("resolveAndroidNDK = %q, want %q", got, want)
	}
}
