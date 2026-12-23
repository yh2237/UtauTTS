package safetensors

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
)

const maxHeaderSize = 100_000_000

type Tensor struct {
	Shape []int
	Data  []float32
}

func Read(data []byte) (map[string]Tensor, map[string]string, error) {
	reader := bytes.NewReader(data)
	entries, metadata, err := readHeader(reader)
	if err != nil {
		return nil, nil, err
	}
	body := data[len(data)-reader.Len():]
	tensors := make(map[string]Tensor, len(entries))
	for name, raw := range entries {
		tensor, err := readTensor(raw, body)
		if err != nil {
			return nil, nil, fmt.Errorf("safetensors %s: %w", name, err)
		}
		tensors[name] = tensor
	}
	return tensors, metadata, nil
}

// ReadMetadataは、ファイルのヘッダーだけを読んで __metadata__ を返す。
func ReadMetadata(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	_, metadata, err := readHeader(file)
	return metadata, err
}

func readHeader(r io.Reader) (map[string]json.RawMessage, map[string]string, error) {
	var size uint64
	if err := binary.Read(r, binary.LittleEndian, &size); err != nil {
		return nil, nil, fmt.Errorf("safetensors header size: %w", err)
	}
	if size > maxHeaderSize {
		return nil, nil, fmt.Errorf("safetensors: header size %d", size)
	}
	data, err := io.ReadAll(io.LimitReader(r, int64(size)))
	if err == nil && uint64(len(data)) < size {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, nil, fmt.Errorf("safetensors header: %w", err)
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, nil, fmt.Errorf("safetensors header: %w", err)
	}
	metadata := map[string]string{}
	if raw, ok := entries["__metadata__"]; ok {
		if err := json.Unmarshal(raw, &metadata); err != nil {
			return nil, nil, fmt.Errorf("safetensors metadata: %w", err)
		}
		delete(entries, "__metadata__")
	}
	return entries, metadata, nil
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
