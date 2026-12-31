package plugin

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/modelstore"
)

func TestModelUsesIdentityStoredInsideModel(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "arbitrary-filename.json")
	data := []byte(`{
  "id":"intonation.example", "display_name":"Example model", "description":"self described",
  "version":8, "feature_version":1,
  "mode":"intonation_frame_tcn_accent_bounded", "duration_weights":{},
  "frame_pitch":{"feature_names":["bias"],"input_weights":[[0]],"input_bias":[0],"layers":[],"output_weight":[0],"output_bias":0,"frame_ms":10,"low_cents":-100,"high_cents":100},
  "metrics":{}, "training":{}
}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	models, err := DiscoverModels([]string{directory})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "intonation.example" || models[0].DisplayName != "Example model" {
		t.Fatalf("models = %#v", models)
	}
	wantHash := fmt.Sprintf("%x", sha256.Sum256(data))
	if models[0].SHA256 != wantHash || models[0].FeatureVersion != 1 {
		t.Fatalf("model provenance = sha256 %q feature %d", models[0].SHA256, models[0].FeatureVersion)
	}
}

func TestModelWithoutIdentityIsNotCatalogued(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "filename-must-not-become-an-id.json")
	data := []byte(`{
  "version":8, "feature_version":1, "mode":"intonation_frame_tcn_accent_bounded",
  "duration_weights":{},
  "frame_pitch":{"frame_ms":10,"low_cents":-100,"high_cents":100},
  "metrics":{}, "training":{}
}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	models, err := DiscoverModels([]string{directory})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 0 {
		t.Fatalf("identity-free model was catalogued from its filename: %#v", models)
	}
}

func TestInvalidModelIsReported(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "broken.json"), []byte(`{"version":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverModels([]string{directory}); err == nil {
		t.Fatal("invalid model was silently ignored")
	}
}

func TestRepositoryBundlesSelfDescribingModels(t *testing.T) {
	models, err := DiscoverModels(DefaultModelDirectories())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) == 0 {
		t.Fatal("no bundled self-describing models found")
	}
	if models[0].ID != "frame-intonation-tcn-v12" {
		t.Fatalf("default model = %q, want metadata-priority frame-intonation-tcn-v12", models[0].ID)
	}
	for _, model := range models {
		if model.ID == "" || model.DisplayName == "" {
			t.Fatalf("incomplete bundled model: %#v", model)
		}
	}
}

func testSafetensorsMetadata(metadata string) []byte {
	header := `{"__metadata__":` + metadata + `}`
	data := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	return append(data, header...)
}

func writeSafetensorsModel(t *testing.T, path, metadata string) {
	t.Helper()
	if err := os.WriteFile(path, testSafetensorsMetadata(metadata), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestJSONModelDefaultsLanguageToJapanese(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "legacy.json")
	data := []byte(`{
  "id":"legacy", "display_name":"Legacy",
  "version":8, "feature_version":1,
  "mode":"intonation_frame_tcn_accent_bounded", "duration_weights":{},
  "frame_pitch":{"feature_names":["bias"],"input_weights":[[0]],"input_bias":[0],"layers":[],"output_weight":[0],"output_bias":0,"frame_ms":10,"low_cents":-100,"high_cents":100},
  "metrics":{}, "training":{}
}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	models, err := DiscoverModels([]string{directory})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].Language != "ja" {
		t.Fatalf("models = %#v", models)
	}
}

func TestSafetensorsMetadataIsValidatedAndNormalized(t *testing.T) {
	directory := t.TempDir()
	writeSafetensorsModel(t, filepath.Join(directory, "acoustic.safetensors"),
		`{"id":"acoustic","display_name":"Acoustic","kind":"acoustic","language":"EN-us"}`)
	writeSafetensorsModel(t, filepath.Join(directory, "speech-timing-target-v1.safetensors"),
		`{"id":"speech-timing-target-v1","display_name":"Old","kind":"timing","language":"ja"}`)
	writeSafetensorsModel(t, filepath.Join(directory, "bad-language.safetensors"),
		`{"id":"bad-language","display_name":"Bad","kind":"acoustic","language":"fr"}`)
	writeSafetensorsModel(t, filepath.Join(directory, "bad-kind.safetensors"),
		`{"id":"bad-kind","display_name":"Bad","kind":"voice","language":"en"}`)
	writeSafetensorsModel(t, filepath.Join(directory, "bad-prosody.safetensors"),
		`{"id":"bad-prosody","display_name":"Bad","kind":"prosody","language":"ja"}`)

	models, err := DiscoverModels([]string{directory})
	if err == nil {
		t.Fatal("invalid safetensors models were silently skipped")
	}
	for _, want := range []string{"bad-language", "bad-kind", "bad-prosody"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want mention of %s", err, want)
		}
	}
	if strings.Contains(err.Error(), "speech-timing-target-v1") {
		t.Errorf("retired timing model was reported: %v", err)
	}
	if len(models) != 1 || models[0].Language != "en" {
		t.Fatalf("models = %#v", models)
	}
	catalog := &Catalog{files: models}
	if got := catalog.DefaultTensorPath("acoustic", "en-US"); got != models[0].Path {
		t.Fatalf("DefaultTensorPath normalized = %q, want %q", got, models[0].Path)
	}
}

func TestExplicitDirectoryOverridesDuplicateIDWithoutWarning(t *testing.T) {
	directory := t.TempDir()
	data := []byte(`{
  "id":"frame-intonation-tcn-v12", "display_name":"Override",
  "language":"ja",
  "version":8, "feature_version":1,
  "mode":"intonation_frame_tcn_accent_bounded", "duration_weights":{},
  "frame_pitch":{"feature_names":["bias"],"input_weights":[[0]],"input_bias":[0],"layers":[],"output_weight":[0],"output_bias":0,"frame_ms":10,"low_cents":-100,"high_cents":100},
  "metrics":{}, "training":{}
}`)
	path := filepath.Join(directory, "override.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	catalog := DiscoverWithDefaults([]string{directory})
	if len(catalog.Problems) != 0 {
		t.Fatalf("intentional override was reported as a problem: %v", catalog.Problems)
	}
	model, ok := catalog.Model("frame-intonation-tcn-v12")
	if !ok || filepath.Clean(model.Path) != filepath.Clean(path) || model.DisplayName != "Override" {
		t.Fatalf("model = %#v, found=%v", model, ok)
	}
}

func TestPackagedDirectoriesTakePrecedenceOverWorkspaceDirectories(t *testing.T) {
	workspace := t.TempDir()
	packaged := filepath.Join(workspace, "release", "UtauTTS")
	if err := os.MkdirAll(filepath.Join(workspace, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(packaged, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "go.mod"), []byte("module test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	models := modelstore.Directories(filepath.Join(packaged, "tools", "utautts-cli.exe"), workspace)
	if len(models) != 1 || filepath.Clean(models[0]) != filepath.Join(packaged, "models") {
		t.Fatalf("model directories = %#v", models)
	}
}
