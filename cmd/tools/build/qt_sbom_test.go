package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQtFrameworkBinary(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "QtCore.framework", "Versions", "A")
	if !isQtFrameworkBinary(root, filepath.Join(dir, "QtCore")) ||
		isQtFrameworkBinary(root, filepath.Join(dir, "Resources", "Info.plist")) {
		t.Fatal("expected only the framework executable to count as a Qt binary")
	}
}

func TestPruneMacOSAppBundleRemovesQtSql(t *testing.T) {
	app := filepath.Join(t.TempDir(), "UtauTTS.app")
	frameworks := filepath.Join(app, "Contents", "Frameworks")
	core := filepath.Join(frameworks, "QtCore.framework", "Versions", "A", "QtCore")
	writeTestFile(t, core, "qt")
	writeTestFile(t, filepath.Join(frameworks, "QtSql.framework", "Versions", "A", "QtSql"), "qt")
	writeTestFile(t, filepath.Join(app, "Contents", "PlugIns", "sqldrivers", "libqsqlite.dylib"), "qt")
	if err := pruneMacOSAppBundle(app); err != nil {
		t.Fatal(err)
	}
	if _, err := detectQtModules(app, nil); err != nil {
		t.Fatal(err)
	}
	if !fileExists(core) || dirExists(filepath.Join(app, "Contents", "PlugIns", "sqldrivers")) {
		t.Fatal("expected only the unused Qt files to be removed")
	}
}

func TestQtGPLOnlyBinaries(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(`{
		"packages": [
			{"SPDXID":"client","licenseConcluded":"LicenseRef-Qt-Commercial OR LGPL-3.0-only OR GPL-3.0-only"},
			{"SPDXID":"shell","licenseConcluded":"LicenseRef-Qt-Commercial OR GPL-3.0-only"}
		],
		"relationships": [
			{"relationshipType":"CONTAINS","spdxElementId":"client","relatedSpdxElement":"a"},
			{"relationshipType":"CONTAINS","spdxElementId":"shell","relatedSpdxElement":"b"},
			{"relationshipType":"DEPENDS_ON","spdxElementId":"shell","relatedSpdxElement":"a"}
		],
		"files": [
			{"SPDXID":"a","fileName":"./lib/libQt6WaylandClient.so.6.8.3"},
			{"SPDXID":"b","fileName":"./plugins/wayland-shell-integration/libwl-shell-plugin.so"}
		]
	}`), &doc); err != nil {
		t.Fatal(err)
	}
	gplOnly := map[string]string{}
	collectQtGPLOnlyBinaries(doc, gplOnly)
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "lib", "libQt6WaylandClient.so.6"), "client")
	if _, err := detectQtModules(root, gplOnly); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "plugins", "wayland-shell-integration", "libwl-shell-plugin.so"), "shell")
	if _, err := detectQtModules(root, gplOnly); err == nil || !strings.Contains(err.Error(), "only GPL") {
		t.Fatalf("expected GPL-only plugin rejection, got %v", err)
	}
}

func TestVerifyQtSBOM(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T, root string)
		wantErr string
	}{
		{name: "valid", mutate: func(*testing.T, string) {}},
		{name: "missing optional notice on Windows", wantErr: "FFmpeg-OPTIONAL.txt is missing", mutate: func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "licenses", "Qt", "FFmpeg-OPTIONAL.txt")); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "bundled FFmpeg", wantErr: "FFmpeg files must not be bundled", mutate: func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "avcodec-61.dll"), "ffmpeg")
		}},
		{name: "stale FFmpeg notice", wantErr: "obsolete bundled-FFmpeg license file", mutate: func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "licenses", "Qt", "LGPL-2.1.txt"), "stale")
		}},
		{name: "tampered manifest", wantErr: "hash is missing or incorrect", mutate: func(t *testing.T, root string) {
			manifestPath := filepath.Join(root, "licenses", "Qt", "Qt-SBOM-MANIFEST.txt")
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, manifestPath, strings.Replace(string(data), "SHA-256: ", "SHA-256: 0", 1))
		}},
		{name: "unknown Qt library", wantErr: "no matching SBOM module", mutate: func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "Qt6Widgetz.dll"), "qt")
		}},
		{name: "unknown versioned library", wantErr: "no matching SBOM module", mutate: func(t *testing.T, root string) {
			writeTestFile(t, filepath.Join(root, "lib", "libQt6Widgetz.so.6"), "qt")
		}},
		{name: "Linux Wayland without FFmpeg", mutate: func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "licenses", "Qt", "FFmpeg-OPTIONAL.txt")); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"Core", "DBus", "XcbQpa", "WaylandClient", "WaylandEglClientHwIntegration"} {
				writeTestFile(t, filepath.Join(root, "lib", "libQt6"+name+".so.6"), "qt")
			}
			writeTestFile(t, filepath.Join(root, "plugins", "wayland-graphics-integration-client", "libqt-plugin-wayland-egl.so"), "qt")
			const name = "qtwayland-6.0.0.spdx.json"
			const wayland = `{"spdxVersion":"SPDX-2.3","name":"qtwayland-6.0.0","packages":[{"name":"qtwayland"}]}`
			writeTestFile(t, filepath.Join(root, "licenses", "Qt", "sbom", name), wayland)
			manifestPath := filepath.Join(root, "licenses", "Qt", "Qt-SBOM-MANIFEST.txt")
			manifest, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte(wayland))
			writeTestFile(t, manifestPath, string(manifest)+fmt.Sprintf("%s\nSHA-256: %s\n", name, strings.ToUpper(hex.EncodeToString(sum[:]))))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			sbomDir := writeSBOMPackage(t, root)
			writeTestFile(t, filepath.Join(root, "Qt6Core.dll"), "qt")
			tc.mutate(t, root)
			err := verifyQtSBOM(root, sbomDir, true)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func writeSBOMPackage(t *testing.T, root string) string {
	t.Helper()
	packages := map[string][]any{
		"qtbase":        {map[string]any{"name": "qtbase"}},
		"qtdeclarative": {map[string]any{"name": "qtdeclarative"}},
		"qtmultimedia":  {map[string]any{"name": "qtmultimedia"}, map[string]any{"name": "FFmpeg"}},
	}
	sbomDir := filepath.Join(root, "licenses", "Qt", "sbom")
	var manifest strings.Builder
	for _, module := range sbomModules {
		name := module + "-6.0.0.spdx.json"
		data, err := json.Marshal(map[string]any{
			"spdxVersion": "SPDX-2.3",
			"name":        module + "-6.0.0",
			"packages":    packages[module],
		})
		if err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(sbomDir, name), string(data))
		sum := sha256.Sum256(data)
		fmt.Fprintf(&manifest, "%s\nSHA-256: %s\n", name, strings.ToUpper(hex.EncodeToString(sum[:])))
	}
	writeTestFile(t, filepath.Join(root, "licenses", "Qt", "Qt-SBOM-MANIFEST.txt"), manifest.String())
	writeTestFile(t, filepath.Join(root, "licenses", "Qt", "FFmpeg-OPTIONAL.txt"), "optional")
	return sbomDir
}
