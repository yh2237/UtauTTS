package modelstore

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeMetadataSafetensors(t *testing.T, path, metadata string) {
	t.Helper()
	header := `{"__metadata__":` + metadata + `}`
	data := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	data = append(data, header...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

type testModel struct{ metadata string }

func TestLoaderNormalizesMetadataLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.safetensors")
	writeMetadataSafetensors(t, path, `{"id":"demo","kind":"acoustic","language":"EN-us"}`)
	loader := Loader("demo", "acoustic", "en", func(data []byte) (*testModel, error) {
		return &testModel{metadata: string(data)}, nil
	})
	if _, err := loader(path); err != nil {
		t.Fatalf("normalized language was rejected: %v", err)
	}
}

func TestLoaderReportsMissingDefaultModel(t *testing.T) {
	t.Chdir(t.TempDir())
	loader := Loader("missing-timing-model", "timing", "ja", func(data []byte) (*testModel, error) {
		return &testModel{}, nil
	})
	_, err := loader("")
	if err == nil || !strings.Contains(err.Error(), `timing model "missing-timing-model" for ja not found`) {
		t.Fatalf("missing default model error = %v", err)
	}
	path := filepath.Join(t.TempDir(), "missing.safetensors")
	_, err = loader(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("explicit missing model error = %v", err)
	}
}
