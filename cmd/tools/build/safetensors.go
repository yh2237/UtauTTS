package main

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"

	"github.com/yh2237/gograd/torchpth"
)

const wavlmUsedLayers = 6

var wavlmLayerPattern = regexp.MustCompile(`(?:^|\.)encoder\.layers\.(\d+)\.`)

func unusedWavLMTensor(name string) bool {
	match := wavlmLayerPattern.FindStringSubmatch(name)
	if match == nil {
		return false
	}
	layer, err := strconv.Atoi(match[1])
	return err == nil && layer >= wavlmUsedLayers
}

type safetensorEntry struct {
	DType   string   `json:"dtype"`
	Shape   []int64  `json:"shape"`
	Offsets [2]int64 `json:"data_offsets"`
}

func convertTorchCheckpoint(src, dst string, drop func(name string) bool) error {
	tensors, err := torchpth.Read(src)
	if err != nil {
		return fmt.Errorf("%s: %w", src, err)
	}
	var names []string
	for name := range tensors {
		if !drop(name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	header := map[string]safetensorEntry{}
	var offset int64
	for _, name := range names {
		t := tensors[name]
		shape := make([]int64, len(t.Shape))
		for i, dim := range t.Shape {
			shape[i] = int64(dim)
		}
		size := int64(len(t.Data)) * 4
		header[name] = safetensorEntry{DType: "F32", Shape: shape, Offsets: [2]int64{offset, offset + size}}
		offset += size
	}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return err
	}
	for (8+len(headerJSON))%8 != 0 {
		headerJSON = append(headerJSON, ' ')
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	w := bufio.NewWriter(tmp)
	err = binary.Write(w, binary.LittleEndian, uint64(len(headerJSON)))
	if err == nil {
		_, err = w.Write(headerJSON)
	}
	for _, name := range names {
		if err == nil {
			err = binary.Write(w, binary.LittleEndian, tensors[name].Data)
		}
	}
	if err == nil {
		err = w.Flush()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

func pruneSafetensors(path string, drop func(name string) bool) (int, error) {
	src, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer src.Close()
	var prefix [8]byte
	if _, err := io.ReadFull(src, prefix[:]); err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	headerLen := binary.LittleEndian.Uint64(prefix[:])
	if headerLen > 100<<20 {
		return 0, fmt.Errorf("%s: invalid safetensors header length", path)
	}
	header := make([]byte, headerLen)
	if _, err := io.ReadFull(src, header); err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(header, &raw); err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}

	type kept struct {
		name  string
		entry safetensorEntry
	}
	var keep []kept
	removed := 0
	out := map[string]any{}
	for name, value := range raw {
		if name == "__metadata__" {
			out[name] = value
			continue
		}
		if drop(name) {
			removed++
			continue
		}
		var entry safetensorEntry
		if err := json.Unmarshal(value, &entry); err != nil {
			return 0, fmt.Errorf("%s: %s: %w", path, name, err)
		}
		keep = append(keep, kept{name, entry})
	}
	if removed == 0 {
		return 0, nil
	}
	slices.SortFunc(keep, func(a, b kept) int { return cmp.Compare(a.entry.Offsets[0], b.entry.Offsets[0]) })
	var offset int64
	for i := range keep {
		size := keep[i].entry.Offsets[1] - keep[i].entry.Offsets[0]
		entry := keep[i].entry
		entry.Offsets = [2]int64{offset, offset + size}
		out[keep[i].name] = entry
		offset += size
	}
	newHeader, err := json.Marshal(out)
	if err != nil {
		return 0, err
	}
	for (8+len(newHeader))%8 != 0 {
		newHeader = append(newHeader, ' ')
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	binary.LittleEndian.PutUint64(prefix[:], uint64(len(newHeader)))
	if _, err := tmp.Write(prefix[:]); err != nil {
		tmp.Close()
		return 0, err
	}
	if _, err := tmp.Write(newHeader); err != nil {
		tmp.Close()
		return 0, err
	}
	dataBase := 8 + int64(headerLen)
	for _, item := range keep {
		size := item.entry.Offsets[1] - item.entry.Offsets[0]
		n, err := io.Copy(tmp, io.NewSectionReader(src, dataBase+item.entry.Offsets[0], size))
		if err == nil && n != size {
			err = fmt.Errorf("%s: %s: tensor data is truncated", path, item.name)
		}
		if err != nil {
			tmp.Close()
			return 0, err
		}
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	src.Close()
	if err := os.Rename(tmp.Name(), path); err != nil {
		return 0, err
	}
	return removed, nil
}
