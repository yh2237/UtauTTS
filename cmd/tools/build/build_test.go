package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

func TestWebGoLicenses(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := writeWebGoLicenses(root, dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "Go-Web.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{"GO-LICENSE.txt", "github_com_yh2237_utauio-", "golang_org_x_text-", "gopkg_in_yaml_v3-", "Copyright 2009 The Go Authors"} {
		if !strings.Contains(string(data), required) {
			t.Errorf("missing %s", required)
		}
	}
	if strings.Contains(string(data), "github.com/hajimehoshi/go-mp3") {
		t.Error("desktop decoder included in Web notices")
	}
}

func TestCompareReleaseVersions(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"v1.2.3", "v1.2.3", 0},
		{"v1.2.3-beta.1", "v1.2.3", -1},
		{"v1.2.3-beta.2", "v1.2.3-beta.1", 1},
		{"v1.3.0-beta.1", "v1.2.9", 1},
		{"v2.0.0", "v1.99.99", 1},
	}
	for _, tc := range cases {
		got, err := compareReleaseVersions(tc.left, tc.right)
		if err != nil {
			t.Fatalf("compare(%q, %q) error: %v", tc.left, tc.right, err)
		}
		if got != tc.want {
			t.Errorf("compare(%q, %q) = %d, want %d", tc.left, tc.right, got, tc.want)
		}
	}
	if _, err := parseReleaseVersion("1.2.3"); err == nil {
		t.Errorf("expected error for version missing v prefix")
	}
}

func TestCheckReleaseMetadata(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "appinfo.json")
	if err := os.WriteFile(p, []byte(`{"version":"v1.8.0","update_schema":2,"migration_schema":2,"install_layout":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := checkReleaseMetadata(checkOptions{
		AppInfoPath:             p,
		ExpectedVersion:         "v1.8.0",
		PreviousVersion:         "v1.7.3",
		PreviousUpdateSchema:    2,
		PreviousInstallLayout:   1,
		PreviousMigrationSchema: 1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if meta.Version != "v1.8.0" {
		t.Fatalf("got version %q", meta.Version)
	}
	if _, err := checkReleaseMetadata(checkOptions{
		AppInfoPath:             p,
		PreviousVersion:         "v1.7.3",
		PreviousInstallLayout:   1,
		PreviousMigrationSchema: 2,
	}); err == nil {
		t.Errorf("expected error when install_layout increases without migration_schema bump")
	}
	if _, err := checkReleaseMetadata(checkOptions{
		AppInfoPath:     p,
		PreviousVersion: "v1.8.0",
	}); err == nil {
		t.Errorf("expected error when version is not newer than previous")
	}
}

func TestExtractCP932Zip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bank.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	cp932Name, _, err := transform.String(japanese.ShiftJIS.NewEncoder(), "足立レイ/oto.ini")
	if err != nil {
		t.Fatal(err)
	}
	hdr := &zip.FileHeader{Name: cp932Name, Method: zip.Deflate}
	// Non-UTF8 header flag (bit 11 clear) simulates Windows Shift_JIS ZIP.
	hdr.NonUTF8 = true
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("a.wav=あ,0,0,0,0,0\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := zw.Create("音源/readme.txt"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "out")
	if err := extractCP932Zip(zipPath, outDir); err != nil {
		t.Fatalf("extractCP932Zip failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(outDir, "足立レイ", "oto.ini"))
	if err != nil {
		t.Fatalf("expected decoded Japanese filename: %v", err)
	}
	if !strings.Contains(string(got), "a.wav=あ") {
		t.Errorf("unexpected content: %q", string(got))
	}
	if !fileExists(filepath.Join(outDir, "音源", "readme.txt")) {
		t.Error("UTF-8 filename was not kept")
	}
}

func TestValidateReadelfOutput(t *testing.T) {
	if err := validateReadelfOutput("0000 R_X86_64_GLOB_DAT foo", "0x01 (NEEDED) libQt6Core.so", "utautts"); err != nil {
		t.Errorf("unexpected error on clean binary: %v", err)
	}
	if err := validateReadelfOutput("0000 R_X86_64_COPY foo", "", "utautts"); err == nil {
		t.Errorf("expected error for COPY relocation")
	}
	if err := validateReadelfOutput("", "0x16 (TEXTREL) 0x0", "utautts"); err == nil {
		t.Errorf("expected error for TEXTREL")
	}
}

func TestCollectQtLicenses(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "licenses", "Qt", "LGPL-3.0.txt"), "LGPL3")
	writeTestFile(t, filepath.Join(root, "licenses", "Qt", "GPL-3.0.txt"), "GPL3")
	writeTestFile(t, filepath.Join(root, "licenses", "Qt", "THIRD-PARTY.txt"), "Qt component terms")
	writeTestFile(t, filepath.Join(root, "licenses", "ICU", "LICENSE.txt"), "ICU")

	qtBase := filepath.Join(root, "sdk")
	qtRoot := filepath.Join(qtBase, "6.8.3", "mingw_64")
	writeTestFile(t, filepath.Join(qtRoot, "lib", "cmake", "Qt6", "Qt6Config.cmake"),
		"QT_VERSION_MAJOR 6\nQT_VERSION_MINOR 8\nQT_VERSION_PATCH 3\n")
	for _, mod := range []string{"qtbase", "qtdeclarative", "qtmultimedia", "qtwayland"} {
		writeTestFile(t, filepath.Join(qtRoot, "sbom", mod+"-6.8.3.spdx.json"), `{"spdxVersion":"SPDX-2.3","name":"`+mod+`-6.8.3","packages":[]}`)
	}
	for _, rel := range []string{
		"gcc/COPYING", "gcc/COPYING.LIB", "gcc/COPYING.RUNTIME",
		"mingw-w64/COPYING", "mingw-w64/COPYING.MinGW-w64-runtime.txt",
		"mingw-w64/COPYING.MinGW-w64.txt", "winpthreads/COPYING",
	} {
		writeTestFile(t, filepath.Join(qtBase, "Tools", "mingw1310_64", "licenses", filepath.FromSlash(rel)), rel)
	}

	for _, platform := range []string{"windows", "macos", "linux"} {
		pkgDir := filepath.Join(root, "pkg-"+platform)
		auditDir := filepath.Join(root, "audit-"+platform)
		var scanDir string
		var scanRoots []string
		switch platform {
		case "windows":
			scanDir = filepath.Join(pkgDir, "app")
			scanRoots = []string{scanDir}
		case "macos":
			scanDir = filepath.Join(pkgDir, "UtauTTS.app")
			scanRoots = []string{scanDir}
		case "linux":
			scanDir = filepath.Join(pkgDir, "plugins")
			writeTestFile(t, filepath.Join(pkgDir, "lib", "libQt6Core.so.6"), "ok")
		}
		writeTestFile(t, filepath.Join(scanDir, "Qt6Core.dll"), "ok")
		writeTestFile(t, filepath.Join(pkgDir, "licenses", "Qt", "LGPL-2.1.txt"), "stale")
		writeTestFile(t, filepath.Join(pkgDir, "licenses", "Qt", "FFmpeg-OPTIONAL.txt"), "stale")
		writeTestFile(t, filepath.Join(pkgDir, "licenses", "Qt", "sbom", "old.json"), "stale")

		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: pkgDir,
			Platform:    platform,
			QtRoot:      qtRoot,
			ScanRoots:   scanRoots,
			AuditDir:    auditDir,
		}); err != nil {
			t.Fatalf("collectQtLicenses(%s) failed: %v", platform, err)
		}

		for file, snippet := range map[string]string{
			"Qt-THIRD-PARTY-ATTRIBUTIONS.txt": "Qt component terms",
			"Qt-SOURCE-OFFER.txt":             "https://download.qt.io/archive/qt/6.8/6.8.3/submodules/",
		} {
			data, err := os.ReadFile(filepath.Join(pkgDir, "licenses", "Qt", file))
			if err != nil || !strings.Contains(string(data), snippet) {
				t.Errorf("%s: %s missing %q: %v", platform, file, snippet, err)
			}
		}
		required := []string{
			"licenses/Qt/LGPL-3.0.txt",
			"licenses/Qt/GPL-3.0.txt",
			"licenses/Qt/Qt-SOURCE-OFFER.txt",
			"licenses/Qt/Qt-RELINK-INSTRUCTIONS.txt",
			"licenses/Qt/Qt-THIRD-PARTY-ATTRIBUTIONS.txt",
			"licenses/Qt/Qt-SBOM-MANIFEST.txt",
		}
		if platform == "linux" {
			required = append(required, "licenses/ICU/LICENSE.txt")
			if fileExists(filepath.Join(pkgDir, "licenses", "Qt", "FFmpeg-OPTIONAL.txt")) {
				t.Errorf("linux: FFmpeg-OPTIONAL.txt should not be written")
			}
			if !fileExists(filepath.Join(auditDir, "qtwayland-6.8.3.spdx.json")) {
				t.Errorf("linux: qtwayland SBOM was not copied to the audit directory")
			}
		} else {
			required = append(required, "licenses/Qt/FFmpeg-OPTIONAL.txt")
		}
		for _, req := range required {
			if !fileExists(filepath.Join(pkgDir, filepath.FromSlash(req))) {
				t.Errorf("%s: missing %s", platform, req)
			}
		}
		if fileExists(filepath.Join(pkgDir, "licenses", "Qt", "LGPL-2.1.txt")) {
			t.Errorf("%s: stale LGPL-2.1.txt was not removed", platform)
		}
		if dirExists(filepath.Join(pkgDir, "licenses", "Qt", "sbom")) {
			t.Errorf("%s: stale licenses/Qt/sbom was not removed", platform)
		}
		if platform == "windows" {
			if !fileExists(filepath.Join(pkgDir, "licenses", "MinGW", "gcc-COPYING")) {
				t.Errorf("windows: missing MinGW license copy")
			}
		}

		writeTestFile(t, filepath.Join(scanDir, "avcodec-61.dll"), "bad")
		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: pkgDir,
			Platform:    platform,
			QtRoot:      qtRoot,
			ScanRoots:   scanRoots,
			AuditDir:    auditDir,
		}); err == nil {
			t.Errorf("%s: expected error when bundled FFmpeg file is present", platform)
		}
	}
}
