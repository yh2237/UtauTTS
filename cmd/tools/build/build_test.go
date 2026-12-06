package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"
)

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

func TestManifestIntegrity(t *testing.T) {
	seen := map[string]bool{}
	all := append(append([]pinnedAsset(nil), referenceModelAssets...), wavlmConfigAsset, wavlmWeightsAsset)
	for _, a := range all {
		if seen[a.Name] {
			t.Errorf("duplicate asset name: %s", a.Name)
		}
		seen[a.Name] = true
		if len(a.SHA256) != 64 {
			t.Errorf("invalid sha256 length for %s: %d", a.Name, len(a.SHA256))
		}
		if _, err := hex.DecodeString(a.SHA256); err != nil {
			t.Errorf("invalid sha256 hex for %s: %v", a.Name, err)
		}
	}
	for _, h := range []string{bundledVoicebankSHA256, openJTalkDictSHA256, ortSHA256} {
		if len(h) != 64 {
			t.Errorf("invalid sha256 length: %s", h)
		}
		if _, err := hex.DecodeString(h); err != nil {
			t.Errorf("invalid sha256 hex %s: %v", h, err)
		}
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
}

func TestStageToolFoldersCopiesReadme(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"resamplers", "wavtools"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "README.md"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pkg := filepath.Join(t.TempDir(), "pkg")
	if err := stageToolFolders(root, pkg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"resamplers", "wavtools"} {
		got, err := os.ReadFile(filepath.Join(pkg, name, "README.md"))
		if err != nil || string(got) != name {
			t.Errorf("%s/README.md = %q, %v", name, got, err)
		}
	}
	if err := os.Remove(filepath.Join(root, "wavtools", "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := stageToolFolders(root, filepath.Join(t.TempDir(), "pkg")); err == nil {
		t.Error("stageToolFolders succeeded without wavtools/README.md")
	}
}

func TestCreateZipGoKeepsEmptyToolFolders(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), "pkg")
	for _, name := range []string{"resamplers", "wavtools"} {
		if err := os.MkdirAll(filepath.Join(pkg, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(pkg, "utautts.exe"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "pkg.zip")
	if err := createZipGo(pkg, zipPath); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	entries := map[string]bool{}
	for _, file := range reader.File {
		entries[file.Name] = file.FileInfo().IsDir()
	}
	for _, name := range []string{"resamplers/", "wavtools/"} {
		if isDir, ok := entries[name]; !ok || !isDir {
			t.Errorf("zip lacks directory entry %s: %v", name, entries)
		}
	}
	if isDir, ok := entries["utautts.exe"]; !ok || isDir {
		t.Errorf("zip lacks file entry utautts.exe: %v", entries)
	}
}

func TestExtractTarGzStripAndAllowlist(t *testing.T) {
	dir := t.TempDir()
	tgzPath := filepath.Join(dir, "pkg.tgz")
	f, err := os.Create(tgzPath)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	writeEntry := func(name, body string) {
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	writeEntry("package/dist/keep.js", "ok")
	writeEntry("package/dist/skip.js", "no")
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "out")
	if err := extractTarGz(tgzPath, outDir, 2, []string{"package/dist/keep.js"}); err != nil {
		t.Fatalf("extractTarGz failed: %v", err)
	}
	if !fileExists(filepath.Join(outDir, "keep.js")) {
		t.Errorf("expected keep.js to be extracted")
	}
	if fileExists(filepath.Join(outDir, "skip.js")) {
		t.Errorf("skip.js should not have been extracted")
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

func TestIsPrunedQtFile(t *testing.T) {
	if !isPrunedQtFile("avcodec-61.dll") || !isPrunedQtFile("libffmpegmediaplugin.dylib") || !isPrunedQtFile("Qt6Svg.dll") {
		t.Errorf("expected FFmpeg/SVG files to be pruned")
	}
	if isPrunedQtFile("Qt6Core.dll") || isPrunedQtFile("Qt6QuickControls2Fusion.dll") {
		t.Errorf("Fusion and Core Qt files must not be pruned")
	}
}

func TestFindVersionedKit(t *testing.T) {
	dir := t.TempDir()
	for _, ver := range []string{"6.7.2", "6.10.0", "6.8.3"} {
		marker := filepath.Join(dir, ver, "wasm_singlethread", "bin", "qt-cmake")
		if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := findVersionedKit(dir, "wasm_singlethread", "bin/qt-cmake")
	want := filepath.Join(dir, "6.10.0", "wasm_singlethread")
	if got != want {
		t.Errorf("findVersionedKit = %q, want %q", got, want)
	}
}

func TestParseQtVersionFromConfig(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "Qt6Config.cmake")
	content := `set(QT_VERSION_MAJOR 6)
set(QT_VERSION_MINOR 8)
set(QT_VERSION_PATCH 3)
`
	if err := os.WriteFile(cfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	maj, min, pat, err := parseQtVersionFromConfig(cfg)
	if err != nil {
		t.Fatalf("parseQtVersionFromConfig failed: %v", err)
	}
	if maj != "6" || min != "8" || pat != "3" {
		t.Fatalf("got %s.%s.%s, want 6.8.3", maj, min, pat)
	}
}

func TestCollectQtLicensesWindowsAndMacOS(t *testing.T) {
	root := t.TempDir()
	write := func(p, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write(filepath.Join(root, "licenses", "Qt", "LGPL-3.0.txt"), "LGPL3")
	write(filepath.Join(root, "licenses", "Qt", "GPL-3.0.txt"), "GPL3")

	qtBase := filepath.Join(root, "sdk")
	qtRoot := filepath.Join(qtBase, "6.8.3", "mingw_64")
	write(filepath.Join(qtRoot, "lib", "cmake", "Qt6", "Qt6Config.cmake"),
		"QT_VERSION_MAJOR 6\nQT_VERSION_MINOR 8\nQT_VERSION_PATCH 3\n")
	for _, mod := range []string{"qtbase", "qtdeclarative", "qtmultimedia"} {
		write(filepath.Join(qtRoot, "sbom", mod+"-6.8.3.spdx.json"), `{"spdxVersion":"SPDX-2.3","name":"`+mod+`-6.8.3","packages":[]}`)
	}
	for _, rel := range []string{
		"gcc/COPYING", "gcc/COPYING.LIB", "gcc/COPYING.RUNTIME",
		"mingw-w64/COPYING", "mingw-w64/COPYING.MinGW-w64-runtime.txt",
		"mingw-w64/COPYING.MinGW-w64.txt", "winpthreads/COPYING",
	} {
		write(filepath.Join(qtBase, "Tools", "mingw1310_64", "licenses", filepath.FromSlash(rel)), rel)
	}

	for _, platform := range []string{"windows", "macos"} {
		pkgDir := filepath.Join(root, "pkg-"+platform)
		auditDir := filepath.Join(root, "audit-"+platform)
		scanDir := filepath.Join(pkgDir, "app")
		if platform == "macos" {
			scanDir = filepath.Join(pkgDir, "UtauTTS.app")
		}
		write(filepath.Join(scanDir, "Qt6Core.dll"), "ok")
		write(filepath.Join(pkgDir, "licenses", "Qt", "LGPL-2.1.txt"), "stale")
		write(filepath.Join(pkgDir, "licenses", "Qt", "sbom", "old.json"), "stale")

		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: pkgDir,
			Platform:    platform,
			QtRoot:      qtRoot,
			ScanRoot:    scanDir,
			AuditDir:    auditDir,
		}); err != nil {
			t.Fatalf("collectQtLicenses(%s) failed: %v", platform, err)
		}

		for _, req := range []string{
			"licenses/Qt/LGPL-3.0.txt",
			"licenses/Qt/GPL-3.0.txt",
			"licenses/Qt/Qt-SOURCE-OFFER.txt",
			"licenses/Qt/Qt-RELINK-INSTRUCTIONS.txt",
			"licenses/Qt/Qt-THIRD-PARTY-ATTRIBUTIONS.txt",
			"licenses/Qt/FFmpeg-OPTIONAL.txt",
			"licenses/Qt/Qt-SBOM-MANIFEST.txt",
		} {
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

		write(filepath.Join(scanDir, "avcodec-61.dll"), "bad")
		if err := collectQtLicenses(qtLicenseOptions{
			Root:        root,
			PackageRoot: pkgDir,
			Platform:    platform,
			QtRoot:      qtRoot,
			ScanRoot:    scanDir,
			AuditDir:    auditDir,
		}); err == nil {
			t.Errorf("%s: expected error when bundled FFmpeg file is present", platform)
		}
	}
}

func TestInstallProsodyModel(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "models")

	validSrc := filepath.Join(dir, "valid.json")
	validJSON := "{\r\n  \"id\": \"test-model-v1\",\r\n  \"display_name\": \"Test Model\",\r\n  \"license\": \"MIT\",\r\n  \"license_notices\": [\"licenses/TEST-NOTICE.txt\"]\r\n}\r\n"
	if err := os.WriteFile(validSrc, []byte(validJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	dst, id, name, err := installProsodyModel(installModelOptions{ModelPath: validSrc, DestDir: dest})
	if err != nil {
		t.Fatalf("installProsodyModel valid failed: %v", err)
	}
	if id != "test-model-v1" || name != "Test Model" || filepath.Base(dst) != "test-model-v1.json" {
		t.Fatalf("unexpected result: dst=%q id=%q name=%q", dst, id, name)
	}
	outBytes, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(outBytes), "\r\n") {
		t.Errorf("expected LF line endings in installed model")
	}

	legacySrc := filepath.Join(dir, "legacy.json")
	if err := os.WriteFile(legacySrc, []byte("{\n  \"license\": \"MIT\",\n  \"license_notices\": [\"licenses/TEST.txt\"]\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst2, id2, name2, err := installProsodyModel(installModelOptions{
		ModelPath:   legacySrc,
		DestDir:     dest,
		ID:          "legacy-v1",
		DisplayName: "Legacy Model",
		Description: "migrated",
	})
	if err != nil {
		t.Fatalf("installProsodyModel migration failed: %v", err)
	}
	if id2 != "legacy-v1" || name2 != "Legacy Model" || !fileExists(dst2) {
		t.Fatalf("unexpected migrated result: dst=%q id=%q name=%q", dst2, id2, name2)
	}

	if _, _, _, err := installProsodyModel(installModelOptions{
		ModelPath:   validSrc,
		DestDir:     dest,
		ID:          "override",
		DisplayName: "Override",
	}); err == nil {
		t.Errorf("expected error when passing migration args to model with existing identity")
	}

	badNoticeSrc := filepath.Join(dir, "bad-notice.json")
	if err := os.WriteFile(badNoticeSrc, []byte(`{"id":"bad","display_name":"Bad","license":"MIT","license_notices":["licenses/../secret.txt"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := installProsodyModel(installModelOptions{ModelPath: badNoticeSrc, DestDir: dest}); err == nil {
		t.Errorf("expected error for path traversal in license_notices")
	}
}

func TestCollectAndVerifyGoLicenses(t *testing.T) {
	root, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	pkgDir := t.TempDir()
	if err := collectGoLicenses(root, "go", nil, pkgDir, ""); err != nil {
		t.Fatalf("collectGoLicenses failed: %v", err)
	}
	if err := verifyGoLicenses(root, "go", nil, pkgDir, ""); err != nil {
		t.Fatalf("verifyGoLicenses failed on fresh collection: %v", err)
	}

	stale := filepath.Join(pkgDir, "licenses", "Go", "APACHE-2.0.txt")
	writeTestFile(t, stale, "stale")
	if err := verifyGoLicenses(root, "go", nil, pkgDir, ""); err == nil || !strings.Contains(err.Error(), "APACHE-2.0.txt") {
		t.Fatalf("expected error for unexpected license file, got %v", err)
	}
	_ = os.Remove(stale)

	goLic := filepath.Join(pkgDir, "licenses", "Go", "GO-LICENSE.txt")
	if err := os.Remove(goLic); err != nil {
		t.Fatal(err)
	}
	if err := verifyGoLicenses(root, "go", nil, pkgDir, ""); err == nil || !strings.Contains(err.Error(), "GO-LICENSE.txt") {
		t.Fatalf("expected error for missing GO-LICENSE.txt, got %v", err)
	}
}

func TestWebServeHandler(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "index.html"), "<!doctype html><title>ok</title>")
	writeTestFile(t, filepath.Join(dir, "app.wasm"), "\x00asm\x01\x00\x00\x00")

	handler := newWebServeHandler(dir, true)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
		t.Errorf("COOP = %q, want same-origin", got)
	}
	if got := rec.Header().Get("Cross-Origin-Embedder-Policy"); got != "credentialless" {
		t.Errorf("COEP = %q, want credentialless", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	recWasm := httptest.NewRecorder()
	handler.ServeHTTP(recWasm, httptest.NewRequest(http.MethodGet, "/app.wasm", nil))
	if recWasm.Code != http.StatusOK {
		t.Fatalf("GET /app.wasm status = %d, want 200", recWasm.Code)
	}
	if got := recWasm.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/wasm") {
		t.Errorf("wasm Content-Type = %q, want application/wasm", got)
	}

	noCoopRec := httptest.NewRecorder()
	newWebServeHandler(dir, false).ServeHTTP(noCoopRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := noCoopRec.Header().Get("Cross-Origin-Opener-Policy"); got != "" {
		t.Errorf("expected empty COOP when disabled, got %q", got)
	}
}
