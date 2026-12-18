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

func TestVerifyQtSBOMDetectsVersionedLinuxLibraries(t *testing.T) {
	root := t.TempDir()
	sbomDir := writeSBOMPackage(t, root)
	writeTestFile(t, filepath.Join(root, "lib", "libQt6Core.so.6"), "qt")
	if err := verifyQtSBOM(root, sbomDir, true); err != nil {
		t.Fatalf("versioned Qt library was not detected: %v", err)
	}
	waylandName := "qtwayland-6.0.0.spdx.json"
	wayland := []byte(`{"spdxVersion":"SPDX-2.3","name":"qtwayland-6.0.0","packages":[{"name":"qtwayland"}]}`)
	writeTestFile(t, filepath.Join(sbomDir, waylandName), string(wayland))
	manifestPath := filepath.Join(root, "licenses", "Qt", "Qt-SBOM-MANIFEST.txt")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wayland)
	writeTestFile(t, manifestPath, string(manifest)+fmt.Sprintf("%s\nSHA-256: %s\n", waylandName, strings.ToUpper(hex.EncodeToString(sum[:]))))
	if err := verifyQtSBOM(root, sbomDir, true); err != nil {
		t.Fatalf("optional qtwayland SBOM was rejected: %v", err)
	}
	writeTestFile(t, filepath.Join(root, "lib", "libQt6Widgetz.so.6"), "qt")
	if err := verifyQtSBOM(root, sbomDir, true); err == nil || !strings.Contains(err.Error(), "no matching SBOM module") {
		t.Fatalf("unknown versioned Qt library error = %v", err)
	}
}

func TestVerifyQtSBOM(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T, root string)
		wantErr string
	}{
		{name: "valid", mutate: func(*testing.T, string) {}},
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
