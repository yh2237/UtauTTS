package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyAndCheckModelNotices(t *testing.T) {
	repository := t.TempDir()
	for _, name := range []string{"MODEL-NOTICE.txt", "LEGACY.txt", "FOLDER-NOTICE.txt", "EMBEDDED-NOTICE.txt"} {
		writeTestFile(t, filepath.Join(repository, "licenses", name), name)
	}
	models := filepath.Join(repository, "models")
	writeTestFile(t, filepath.Join(models, "voice-v1.json"), `{"license":"CC0","license_notices":["licenses/MODEL-NOTICE.txt"]}`)
	writeTestFile(t, filepath.Join(models, "legacy-v1.json"), `{"license":"CC0","license_notice":"licenses/LEGACY.txt"}`)
	writeTestFile(t, filepath.Join(models, "reference", "notices.json"), `{"license":"Apache-2.0","license_notices":["licenses/FOLDER-NOTICE.txt"]}`)
	writeTestFile(t, filepath.Join(models, "reference", "config.json"), `{"vocab":{}}`)
	embedded := filepath.Join(repository, "embedded")
	header := `{"__metadata__":{"license":"CC BY 4.0","license_notices":"licenses/EMBEDDED-NOTICE.txt licenses/MODEL-NOTICE.txt"}}`
	size := []byte{byte(len(header)), 0, 0, 0, 0, 0, 0, 0}
	writeTestFile(t, filepath.Join(embedded, "timing", "timing-v1.safetensors"), string(size)+header)

	packageRoot := t.TempDir()
	if err := copyModelNotices(models, embedded, packageRoot, repository, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"MODEL-NOTICE.txt", "LEGACY.txt", "FOLDER-NOTICE.txt", "EMBEDDED-NOTICE.txt"} {
		if data, err := os.ReadFile(filepath.Join(packageRoot, "licenses", name)); err != nil || string(data) != name {
			t.Fatalf("%s = %q, %v", name, data, err)
		}
	}
	if err := copyModelNotices(models, embedded, packageRoot, "", true); err != nil {
		t.Fatal(err)
	}
	missing := t.TempDir()
	writeTestFile(t, filepath.Join(missing, "licenses", "MODEL-NOTICE.txt"), "notice body")
	if err := copyModelNotices(models, embedded, missing, "", true); err == nil || !strings.Contains(err.Error(), "packaged license notice is missing") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCopyModelNoticesRequiresMetadata(t *testing.T) {
	missingNotices := t.TempDir()
	writeTestFile(t, filepath.Join(missingNotices, "voice-v1.json"), `{"license":"CC0"}`)
	err := copyModelNotices(missingNotices, "", t.TempDir(), t.TempDir(), false)
	if err == nil || !strings.Contains(err.Error(), "license_notices is required") {
		t.Fatalf("unexpected error: %v", err)
	}
	missingLicense := t.TempDir()
	writeTestFile(t, filepath.Join(missingLicense, "voice-v1.json"), `{"license_notices":["licenses/A.txt"]}`)
	err = copyModelNotices(missingLicense, "", t.TempDir(), t.TempDir(), false)
	if err == nil || !strings.Contains(err.Error(), "license is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseModelNoticePath(t *testing.T) {
	for _, value := range []string{"licenses/A.txt", "licenses/openjtalk/LICENSE.txt", "licenses/a/b-c_d.txt"} {
		if _, err := parseModelNoticePath(value); err != nil {
			t.Fatalf("%q: %v", value, err)
		}
	}
	for _, value := range []string{
		"", "licenses", "licenses//A.txt", "licenses/./A.txt", "licenses/../A.txt",
		"/licenses/A.txt", "models/A.txt", `licenses\A.txt`, " licenses/A.txt", "licenses/A:B.txt",
	} {
		if _, err := parseModelNoticePath(value); err == nil {
			t.Fatalf("%q: expected an error", value)
		}
	}
}

func writeTestFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
