package safetensors

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestReadMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model.safetensors")
	read := func(data []byte) (map[string]string, error) {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return ReadMetadata(path)
	}
	header := `{"__metadata__":{"id":"demo","language":"ja"},"w":{"dtype":"F32","shape":[1],"data_offsets":[0,4]}}`
	file := append(binary.LittleEndian.AppendUint64(nil, uint64(len(header))), header...)

	metadata, err := read(file)
	if err != nil || len(metadata) != 2 || metadata["id"] != "demo" || metadata["language"] != "ja" {
		t.Fatalf("metadata = %v, %v", metadata, err)
	}
	if _, _, err := Read(file); err == nil {
		t.Error("Read accepted a file without tensor data")
	}
	for _, data := range [][]byte{file[:4], file[:len(file)-1]} {
		if _, err := read(data); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%d bytes: %v", len(data), err)
		}
	}
	oversized := binary.LittleEndian.AppendUint64(nil, maxHeaderSize+1)
	if _, err := read(oversized); err == nil || errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("oversized header: %v", err)
	}
}
