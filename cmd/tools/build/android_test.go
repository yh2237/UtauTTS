package main

import (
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

func TestStageAndroidAssetsCopiesOnlyRuntimeFiles(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt", "THIRD_PARTY_NOTICES-ANDROID.txt", "licenses/APACHE-2.0.txt", "licenses/Qt/LGPL-3.0.txt", "models/README.md", "voice/README.md"} {
		writeAndroidFixtureFile(t, filepath.Join(root, filepath.FromSlash(rel)), "fixture "+rel)
	}

	webRelease := filepath.Join(root, "build", "web-release")
	for _, name := range androidAppFiles {
		writeAndroidFixtureFile(t, filepath.Join(webRelease, name), "app "+name)
	}
	writeAndroidFixtureFile(t, filepath.Join(webRelease, "web", "dist", "reference", "huge.onnx"), "excluded")

	webDist := filepath.Join(root, "web", "dist")
	for _, name := range androidEngineFiles {
		writeAndroidFixtureFile(t, filepath.Join(webDist, name), "engine "+name)
	}
	for _, rel := range []string{
		"models/manifest.json", "models/frame-intonation-tcn-v12.json",
		"openjtalk/utautts-openjtalk.js", "openjtalk/dict-manifest.json", "openjtalk/dict/sys.dic",
		"world/utautts-world.js", "world/utautts-world.wasm",
		"voice/manifest.json", "voice/足立レイver3.5.0/a.wav",
	} {
		writeAndroidFixtureFile(t, filepath.Join(webDist, filepath.FromSlash(rel)), "engine "+rel)
	}
	for _, excluded := range []string{"ort/ort.wasm", "reference/fs/inference.json", "out/tmp.bin", "theme.css"} {
		writeAndroidFixtureFile(t, filepath.Join(webDist, filepath.FromSlash(excluded)), "excluded")
	}

	out := filepath.Join(root, "build", "android-assets")
	if err := stageAndroidAssets(root, webRelease, webDist, out); err != nil {
		t.Fatalf("stageAndroidAssets: %v", err)
	}

	for _, rel := range []string{
		"site/index.html", "site/utautts.wasm", "site/web/dist/utautts.wasm",
		"site/web/dist/reference-inference.js",
		"site/web/dist/models/frame-intonation-tcn-v12.json",
		"site/web/dist/openjtalk/dict/sys.dic",
		"site/web/dist/world/utautts-world.wasm",
		"site/web/dist/voice/足立レイver3.5.0/a.wav",
		"legal/LICENSE", "legal/THIRD_PARTY_NOTICES-ANDROID.txt",
		"legal/licenses/APACHE-2.0.txt", "legal/licenses/Qt/LGPL-3.0.txt",
		"legal/models/README.md", "legal/voice/README.md",
	} {
		if !fileExists(filepath.Join(out, filepath.FromSlash(rel))) {
			t.Errorf("staged asset is missing: %s", rel)
		}
	}
	for _, rel := range []string{
		"site/web/dist/ort", "site/web/dist/reference", "site/web/dist/out", "site/theme.css",
	} {
		exists := fileExists(filepath.Join(out, filepath.FromSlash(rel))) || dirExists(filepath.Join(out, filepath.FromSlash(rel)))
		if exists {
			t.Errorf("non-runtime asset was staged: %s", rel)
		}
	}
}

func TestStageAndroidAssetsRejectsUnbuiltWeb(t *testing.T) {
	root := t.TempDir()
	webDist := filepath.Join(root, "web", "dist")
	writeAndroidFixtureFile(t, filepath.Join(webDist, "utautts.wasm"), "wasm")
	writeAndroidFixtureFile(t, filepath.Join(webDist, "models", "manifest.json"), "{}")
	writeAndroidFixtureFile(t, filepath.Join(webDist, "voice", "manifest.json"), "{}")
	if err := stageAndroidAssets(root, filepath.Join(root, "build", "web-release"), webDist, filepath.Join(root, "out")); err == nil {
		t.Fatal("expected an error when index.html is missing")
	}
}

func TestStageAndroidAssetsRequiresOpenJTalkDictionary(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"LICENSE", "LICENSE-SCOPE.md", "THIRD_PARTY_NOTICES.txt", "THIRD_PARTY_NOTICES-ANDROID.txt", "licenses/APACHE-2.0.txt", "models/README.md", "voice/README.md"} {
		writeAndroidFixtureFile(t, filepath.Join(root, filepath.FromSlash(rel)), "fixture")
	}
	webRelease := filepath.Join(root, "build", "web-release")
	for _, name := range androidAppFiles {
		writeAndroidFixtureFile(t, filepath.Join(webRelease, name), "app")
	}
	webDist := filepath.Join(root, "web", "dist")
	for _, name := range androidEngineFiles {
		writeAndroidFixtureFile(t, filepath.Join(webDist, name), "engine")
	}
	for _, rel := range []string{"models/manifest.json", "world/utautts-world.js", "voice/manifest.json", "openjtalk/utautts-openjtalk.js"} {
		writeAndroidFixtureFile(t, filepath.Join(webDist, filepath.FromSlash(rel)), "engine")
	}
	err := stageAndroidAssets(root, webRelease, webDist, filepath.Join(root, "out"))
	if err == nil {
		t.Fatal("expected an error when the Open JTalk dictionary is missing")
	}
}

func TestAndroidEngineFilesKeepHostBridgeDependency(t *testing.T) {
	found := false
	for _, name := range androidEngineFiles {
		if name == "reference-inference.js" {
			found = true
		}
	}
	if !found {
		t.Fatal("reference-inference.js is imported unconditionally by engine-worker.js and must be staged")
	}
}
