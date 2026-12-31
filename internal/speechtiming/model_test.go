package speechtiming

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func safetensorsWithShape(t *testing.T, shape []int) []byte {
	t.Helper()
	header, err := json.Marshal(map[string]any{
		"x": map[string]any{"dtype": "F32", "shape": shape, "data_offsets": []int{0, 0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 8+len(header))
	binary.LittleEndian.PutUint64(data[:8], uint64(len(header)))
	copy(data[8:], header)
	return data
}

func TestLoadTCNRejectsInvalidTensorShapes(t *testing.T) {
	for name, shape := range map[string][]int{
		"negative dimension": {-math.MaxInt/2 - 1},
		"zero dimension":     {0},
		"overflowing size":   {math.MaxInt/2 + 1},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadTCN(safetensorsWithShape(t, shape)); err == nil {
				t.Fatal("invalid tensor shape was accepted")
			}
		})
	}
}

func buildTestTCNSafetensors(t *testing.T, override map[string][]int) []byte {
	t.Helper()
	shapes := map[string][]int{
		"phone.weight":       {2, 2},
		"f0_inp.weight":      {4, 22, 1},
		"f0_inp.bias":        {4},
		"f0_blocks.0.weight": {4, 4, 3},
		"f0_blocks.0.bias":   {4},
		"f0_norms.0.weight":  {4},
		"f0_norms.0.bias":    {4},
		"f0_out.weight":      {1, 4, 1},
		"f0_out.bias":        {1},
	}
	for k, v := range override {
		shapes[k] = v
	}
	headerMap := map[string]any{
		"__metadata__": map[string]string{
			"phones":       "sil a",
			"f0":           "1",
			"f0_context":   "16",
			"f0_kernel":    "3",
			"f0_dilations": "1",
		},
	}
	offset := 0
	for name, shape := range shapes {
		count := 1
		for _, dim := range shape {
			count *= dim
		}
		headerMap[name] = map[string]any{
			"dtype":        "F32",
			"shape":        shape,
			"data_offsets": []int{offset, offset + count*4},
		}
		offset += count * 4
	}
	header, err := json.Marshal(headerMap)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 8+len(header)+offset)
	binary.LittleEndian.PutUint64(data[:8], uint64(len(header)))
	copy(data[8:], header)
	return data
}

func TestLoadTCNRejectsMismatchedBiasAndNormLengths(t *testing.T) {
	if _, err := LoadTCN(buildTestTCNSafetensors(t, nil)); err != nil {
		t.Fatalf("valid test TCN failed: %v", err)
	}
	if _, err := LoadTCN(buildTestTCNSafetensors(t, map[string][]int{"inp.weight": {4, 10, 1}, "out.weight": {2, 4, 1}})); err != nil {
		t.Fatalf("model with unused mel weights failed: %v", err)
	}
	for _, name := range []string{"f0_inp.bias", "f0_blocks.0.bias", "f0_norms.0.weight", "f0_norms.0.bias", "f0_out.bias"} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadTCN(buildTestTCNSafetensors(t, map[string][]int{name: {2}})); err == nil {
				t.Fatalf("short %s was accepted", name)
			}
		})
	}
}

func TestLoadF0HeadRejectsInvalidScale(t *testing.T) {
	get := func(string, int) (tensor, error) { return tensor{}, nil }
	for _, scale := range []string{"NaN", "Inf", "0", "-1"} {
		var model TCN
		err := model.loadF0Head(map[string]string{"f0_context": "16", "f0_scale": scale}, get)
		if err == nil || !strings.Contains(err.Error(), "f0 scale") {
			t.Fatalf("f0_scale=%q: %v", scale, err)
		}
	}
}
