package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yh2237/gograd/autograd"
)

func writeTestSafetensors(t *testing.T, path string, tensors map[string][]float32, order []string) {
	t.Helper()
	header := map[string]any{"__metadata__": map[string]string{"format": "pt"}}
	var data []byte
	for _, name := range order {
		start := len(data)
		for _, v := range tensors[name] {
			data = binary.LittleEndian.AppendUint32(data, math.Float32bits(v))
		}
		header[name] = safetensorEntry{DType: "F32", Shape: []int64{int64(len(tensors[name]))}, Offsets: [2]int64{int64(start), int64(len(data))}}
	}
	encoded, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	file := binary.LittleEndian.AppendUint64(nil, uint64(len(encoded)))
	file = append(append(file, encoded...), data...)
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPruneSafetensorsDropsUnusedWavLMLayers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wavlm.safetensors")
	tensors := map[string][]float32{
		"feature_extractor.conv_layers.0.conv.weight":      {1, 2, 3},
		"encoder.layers.0.attention.rel_attn_embed.weight": {4, 5},
		"encoder.layers.5.final_layer_norm.bias":           {6},
		"encoder.layers.6.final_layer_norm.bias":           {7, 8},
		"encoder.layers.11.attention.k_proj.weight":        {9},
		"encoder.layer_norm.weight":                        {10, 11},
	}
	writeTestSafetensors(t, path, tensors, []string{
		"feature_extractor.conv_layers.0.conv.weight",
		"encoder.layers.6.final_layer_norm.bias",
		"encoder.layers.0.attention.rel_attn_embed.weight",
		"encoder.layers.11.attention.k_proj.weight",
		"encoder.layers.5.final_layer_norm.bias",
		"encoder.layer_norm.weight",
	})

	removed, err := pruneSafetensors(path, unusedWavLMTensor)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2", removed)
	}
	file, err := autograd.OpenSafeTensorFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	want := []string{
		"encoder.layer_norm.weight",
		"encoder.layers.0.attention.rel_attn_embed.weight",
		"encoder.layers.5.final_layer_norm.bias",
		"feature_extractor.conv_layers.0.conv.weight",
	}
	if got := file.Names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
	for _, name := range want {
		values, _, err := file.ReadF32(name)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(values, tensors[name]) {
			t.Errorf("%s = %v, want %v", name, values, tensors[name])
		}
	}
	if file.Metadata["format"] != "pt" {
		t.Errorf("metadata = %v", file.Metadata)
	}

	if removed, err := pruneSafetensors(path, unusedWavLMTensor); err != nil || removed != 0 {
		t.Fatalf("second prune = %d, %v; want 0, nil", removed, err)
	}
}

func TestUnusedWavLMTensorReadsPrefixedNames(t *testing.T) {
	for name, want := range map[string]bool{
		"wavlm.encoder.layers.6.attention.q_proj.weight":         true,
		"wavlm.encoder.layers.10.feed_forward.output_dense.bias": true,
		"wavlm.encoder.layers.5.attention.q_proj.weight":         false,
		"wavlm.encoder.pos_conv_embed.conv.weight_g":             false,
		"masked_spec_embed": false,
	} {
		if got := unusedWavLMTensor(name); got != want {
			t.Errorf("unusedWavLMTensor(%q) = %v, want %v", name, got, want)
		}
	}
}
