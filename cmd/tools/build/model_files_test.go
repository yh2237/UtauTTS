package main

import (
	"encoding/binary"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testSafetensors(metadata string) string {
	header := `{"__metadata__":` + metadata + `}`
	return string(binary.LittleEndian.AppendUint64(nil, uint64(len(header)))) + header
}

func TestStageModels(t *testing.T) {
	root := t.TempDir()
	models := filepath.Join(root, "models")
	writeTestFile(t, filepath.Join(root, "licenses", "A.txt"), "A")
	writeTestFile(t, filepath.Join(root, "licenses", "B.txt"), "B")
	writeTestFile(t, filepath.Join(models, "README.md"), "readme")
	writeTestFile(t, filepath.Join(models, "a-v1.json"), `{"id":"a-v1","display_name":"A","license":"MIT","license_notices":["licenses/A.txt"]}`)
	writeTestFile(t, filepath.Join(models, "b-v1.safetensors"), testSafetensors(`{"id":"b-v1","display_name":"B","kind":"prosody","language":"en","license":"MIT","license_notices":"licenses/B.txt"}`))
	writeTestFile(t, filepath.Join(models, "c-v1.safetensors"), testSafetensors(`{"id":"c-v1","display_name":"C","kind":"acoustic","language":"en","license":"MIT","license_notices":"licenses/B.txt"}`))
	writeTestFile(t, filepath.Join(models, "d-v1.safetensors"), testSafetensors(`{"id":"d-v1","display_name":"D","kind":"timing","language":"ja","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "e-v1.safetensors"), testSafetensors(`{"id":"e-v1","display_name":"E","kind":"prosody","language":"zh","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "f-v1.safetensors"), testSafetensors(`{"id":"f-v1","display_name":"F","kind":"acoustic","language":"zh","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "reference", "config.json"), "{}")

	gui, server := filepath.Join(root, "gui"), filepath.Join(root, "server")
	if err := stageModels(root, "Japanese", gui, server); err != nil {
		t.Fatal(err)
	}
	for _, pkg := range []string{gui, server} {
		if err := requirePackageFiles(pkg, "models/README.md", "models/a-v1.json", "models/b-v1.safetensors", "models/c-v1.safetensors", "models/d-v1.safetensors", "models/e-v1.safetensors", "models/f-v1.safetensors", "licenses/A.txt", "licenses/B.txt"); err != nil {
			t.Error(err)
		}
		if err := requirePackageAbsent(pkg, "models/reference"); err != nil {
			t.Error(err)
		}
	}

	dist := filepath.Join(root, "dist")
	writeTestFile(t, filepath.Join(dist, "old-v1.json"), "{}")
	writeTestFile(t, filepath.Join(dist, "old-v1.safetensors"), "old")
	if err := stageWebModels(models, dist); err != nil {
		t.Fatal(err)
	}
	if manifest, err := os.ReadFile(filepath.Join(dist, "manifest.json")); err != nil || string(manifest) != `{"models":["a-v1.json","b-v1.safetensors","c-v1.safetensors","d-v1.safetensors","e-v1.safetensors","f-v1.safetensors"]}` {
		t.Errorf("manifest = %s, %v", manifest, err)
	}
	if err := requirePackageFiles(dist, "a-v1.json", "b-v1.safetensors", "c-v1.safetensors", "d-v1.safetensors", "e-v1.safetensors", "f-v1.safetensors"); err != nil {
		t.Error(err)
	}
	if err := requirePackageAbsent(dist, "old-v1.json", "old-v1.safetensors"); err != nil {
		t.Error(err)
	}
}

func TestValidateModelDirectoryRejectsMissingOrUnsupportedModels(t *testing.T) {
	root := t.TempDir()
	models := filepath.Join(root, "models")
	writeTestFile(t, filepath.Join(root, "licenses", "A.txt"), "A")
	writeTestFile(t, filepath.Join(models, "a-v1.json"), `{"id":"a-v1","display_name":"A","license":"MIT","license_notices":["licenses/A.txt"]}`)
	if _, err := validateModelDirectory(models); err == nil || !strings.Contains(err.Error(), "required model is missing") {
		t.Fatalf("missing required models: %v", err)
	}
	writeTestFile(t, filepath.Join(models, "b-v1.safetensors"), testSafetensors(`{"id":"b-v1","display_name":"B","kind":"prosody","language":"en","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "c-v1.safetensors"), testSafetensors(`{"id":"c-v1","display_name":"C","kind":"acoustic","language":"en","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "d-v1.safetensors"), testSafetensors(`{"id":"d-v1","display_name":"D","kind":"timing","language":"ja","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "e-v1.safetensors"), testSafetensors(`{"id":"e-v1","display_name":"E","kind":"prosody","language":"zh","license":"MIT","license_notices":"licenses/A.txt"}`))
	writeTestFile(t, filepath.Join(models, "f-v1.safetensors"), testSafetensors(`{"id":"f-v1","display_name":"F","kind":"acoustic","language":"zh","license":"MIT","license_notices":"licenses/A.txt"}`))
	if _, err := validateModelDirectory(models); err != nil {
		t.Fatalf("valid models were rejected: %v", err)
	}
	// 非対応言語の safetensors 抑揚モデルは拒否する。
	writeTestFile(t, filepath.Join(models, "b-v1.safetensors"), testSafetensors(`{"id":"b-v1","display_name":"B","kind":"prosody","language":"ja","license":"MIT","license_notices":"licenses/A.txt"}`))
	if _, err := copyModelFiles(models, filepath.Join(root, "dist")); err == nil || !strings.Contains(err.Error(), "do not support language") {
		t.Fatalf("unsupported prosody safetensors: %v", err)
	}
}

func TestDefaultModel(t *testing.T) {
	models := []modelFile{
		{ID: "old", Kind: modelKindProsody, Language: "ja", DefaultPriority: 10},
		{ID: "new", Kind: modelKindProsody, Language: "ja", DefaultPriority: 140},
		{ID: "english", Kind: modelKindProsody, Language: "en", DefaultPriority: 200},
		{ID: "timing", Kind: modelKindTiming, Language: "ja", DefaultPriority: 200},
	}
	if model, err := defaultModel(models, modelKindProsody, "ja"); err != nil || model.ID != "new" {
		t.Errorf("default = %q, %v", model.ID, err)
	}
	if model, err := defaultModel(models, modelKindAcoustic, "ja"); err == nil {
		t.Errorf("default = %q, want an error", model.ID)
	}
}

func TestInstallBundledModels(t *testing.T) {
	paths, err := listModelFiles(filepath.Join("..", "..", "..", "models"))
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	for _, path := range paths {
		installed, _, err := installModel(installModelOptions{ModelPath: path, DestDir: dest})
		if err != nil {
			t.Error(err)
		} else if filepath.Base(installed) != filepath.Base(path) {
			t.Errorf("%s was installed as %s", path, installed)
		}
	}
	if installed, err := listModelFiles(dest); err != nil || len(installed) != len(paths) {
		t.Errorf("installed = %v, %v", installed, err)
	}
}

func TestInstallModelChecksFields(t *testing.T) {
	dest := t.TempDir()
	install := func(name, content string, opts installModelOptions) error {
		opts.ModelPath, opts.DestDir = filepath.Join(t.TempDir(), name), dest
		writeTestFile(t, opts.ModelPath, content)
		_, _, err := installModel(opts)
		return err
	}
	fields := map[string]string{"id": "demo-v1", "display_name": "Demo", "kind": "timing", "language": "ja", "license": "MIT", "license_notices": "licenses/A.txt"}
	for key := range fields {
		partial := maps.Clone(fields)
		delete(partial, key)
		metadata, _ := json.Marshal(partial)
		if err := install("source.safetensors", testSafetensors(string(metadata)), installModelOptions{}); err == nil {
			t.Errorf("a model without %s was installed", key)
		}
	}
	const noHeads = `{"id":"demo-v1","display_name":"Demo","license":"MIT","license_notices":["licenses/A.txt"]}`
	if err := install("source.json", noHeads, installModelOptions{}); err == nil {
		t.Error("an unreadable prosody model was installed")
	}
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Fatalf("rejected models left files: %v, %v", entries, err)
	}

	legacy := "\uFEFF{\r\n" + `"license":"MIT","license_notice":"licenses/A.txt","version":8,"feature_version":1,"mode":"intonation_frame_tcn_accent_bounded",` +
		`"frame_pitch":{"frame_ms":10,"low_cents":-1,"high_cents":1,"feature_names":["x"],"input_weights":[[0]],"input_bias":[0],"output_weight":[0]}}` + "\r\n"
	if err := install("source.json", legacy, installModelOptions{ID: "legacy-v1", DisplayName: "Legacy"}); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "legacy-v1.json")); err != nil || !strings.HasPrefix(string(data), "{\n") || strings.Contains(string(data), "\r") {
		t.Errorf("installed JSON = %q, %v", data, err)
	}
}
