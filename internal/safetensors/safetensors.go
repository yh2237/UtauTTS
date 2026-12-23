package safetensors

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
)

type Tensor struct {
	Shape []int
	Data  []float32
}

func Read(data []byte) (map[string]Tensor, map[string]string, error) {
	if len(data) < 8 {
		return nil, nil, fmt.Errorf("safetensors: short file")
	}
	size := binary.LittleEndian.Uint64(data[:8])
	if size > uint64(len(data)-8) {
		return nil, nil, fmt.Errorf("safetensors: header size %d", size)
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(data[8:8+size], &header); err != nil {
		return nil, nil, fmt.Errorf("safetensors: %w", err)
	}
	body := data[8+size:]
	tensors := make(map[string]Tensor, len(header))
	metadata := map[string]string{}
	for name, raw := range header {
		if name == "__metadata__" {
			if err := json.Unmarshal(raw, &metadata); err != nil {
				return nil, nil, fmt.Errorf("safetensors metadata: %w", err)
			}
			continue
		}
		tensor, err := readTensor(raw, body)
		if err != nil {
			return nil, nil, fmt.Errorf("safetensors %s: %w", name, err)
		}
		tensors[name] = tensor
	}
	return tensors, metadata, nil
}

func readTensor(raw json.RawMessage, body []byte) (Tensor, error) {
	var entry struct {
		DType   string   `json:"dtype"`
		Shape   []int    `json:"shape"`
		Offsets [2]int64 `json:"data_offsets"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return Tensor{}, err
	}
	width := map[string]int{"F16": 2, "F32": 4}[entry.DType]
	if width == 0 {
		return Tensor{}, fmt.Errorf("dtype %s", entry.DType)
	}
	count := 1
	for _, dim := range entry.Shape {
		if dim <= 0 || count > math.MaxInt/width/dim {
			return Tensor{}, fmt.Errorf("invalid shape %v", entry.Shape)
		}
		count *= dim
	}
	start, end := entry.Offsets[0], entry.Offsets[1]
	if start < 0 || end < start || end > int64(len(body)) || end-start != int64(count*width) {
		return Tensor{}, fmt.Errorf("bad offsets")
	}
	values, source := make([]float32, count), body[start:end]
	for i := range values {
		if width == 2 {
			values[i] = float16(binary.LittleEndian.Uint16(source[i*2:]))
		} else {
			values[i] = math.Float32frombits(binary.LittleEndian.Uint32(source[i*4:]))
		}
	}
	return Tensor{Shape: entry.Shape, Data: values}, nil
}

func float16(bits uint16) float32 {
	sign, exponent, fraction := uint32(bits>>15)<<31, uint32(bits>>10&0x1f), uint32(bits&0x3ff)
	switch exponent {
	case 0:
		return math.Float32frombits(sign | math.Float32bits(float32(fraction)/(1<<24)))
	case 0x1f:
		return math.Float32frombits(sign | 0x7f800000 | fraction<<13)
	}
	return math.Float32frombits(sign | (exponent+112)<<23 | fraction<<13)
}
