package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyAndCheckModelNotices(t *testing.T) {
	repository := t.TempDir()
	notices := []string{"JSON-NOTICE.txt", "LEGACY.txt", "FOLDER-NOTICE.txt", "SAFETENSORS-A.txt", "SAFETENSORS-B.txt"}
	for _, name := range notices {
		writeTestFile(t, filepath.Join(repository, "licenses", name), name)
	}
	models := filepath.Join(repository, "models")
	writeTestFile(t, filepath.Join(models, "voice-v1.json"), `{"license":"CC0","license_notices":["licenses/JSON-NOTICE.txt"]}`)
	writeTestFile(t, filepath.Join(models, "legacy-v1.json"), `{"license":"CC0","license_notice":"licenses/LEGACY.txt"}`)
	writeTestFile(t, filepath.Join(models, "timing-v1.safetensors"), testSafetensors(`{"license":"CC BY 4.0","license_notices":"licenses/SAFETENSORS-A.txt licenses/SAFETENSORS-B.txt"}`))
	writeTestFile(t, filepath.Join(models, "reference", "notices.json"), `{"license":"Apache-2.0","license_notices":["licenses/FOLDER-NOTICE.txt"]}`)
	writeTestFile(t, filepath.Join(models, "reference", "config.json"), `{"vocab":{}}`)

	packageRoot := t.TempDir()
	if err := copyModelNotices(models, packageRoot, repository, false); err != nil {
		t.Fatal(err)
	}
	for _, name := range notices {
		if data, err := os.ReadFile(filepath.Join(packageRoot, "licenses", name)); err != nil || string(data) != name {
			t.Fatalf("%s = %q, %v", name, data, err)
		}
	}
	if err := copyModelNotices(models, packageRoot, "", true); err != nil {
		t.Fatal(err)
	}
	for _, name := range notices {
		packaged := filepath.Join(packageRoot, "licenses", name)
		if err := os.Remove(packaged); err != nil {
			t.Fatal(err)
		}
		if err := copyModelNotices(models, packageRoot, "", true); err == nil || !strings.Contains(err.Error(), "packaged license notice is missing: licenses/"+name) {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
		writeTestFile(t, packaged, name)
	}
}

func TestCopyModelNoticesRequiresMetadata(t *testing.T) {
	for _, tc := range []struct{ name, content, want string }{
		{"voice-v1.json", `{"license":"CC0"}`, "license_notices is required"},
		{"voice-v1.json", `{"license_notices":["licenses/A.txt"]}`, "license is required"},
		{"voice-v1.safetensors", testSafetensors(`{"license":"CC0"}`), "license_notices is required"},
		{"voice-v1.safetensors", testSafetensors(`{"license_notices":"licenses/A.txt"}`), "license is required"},
	} {
		models := t.TempDir()
		writeTestFile(t, filepath.Join(models, tc.name), tc.content)
		if err := copyModelNotices(models, t.TempDir(), t.TempDir(), false); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestValidateNoticePath(t *testing.T) {
	for _, value := range []string{"licenses/A.txt", "licenses/a/b-c_d.txt"} {
		if err := validateNoticePath(value); err != nil {
			t.Fatalf("%q: %v", value, err)
		}
	}
	for _, value := range []string{
		"", "licenses", "licenses/../A.txt",
		"/licenses/A.txt", "models/A.txt", `licenses\A.txt`, " licenses/A.txt", "licenses/A:B.txt",
	} {
		if err := validateNoticePath(value); err == nil {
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
