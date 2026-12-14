//go:build !js

package classic

import (
	"encoding/binary"
	"math/bits"
)

const (
	xxh32Prime1 uint32 = 2654435761
	xxh32Prime2 uint32 = 2246822519
	xxh32Prime3 uint32 = 3266489917
	xxh32Prime4 uint32 = 668265263
	xxh32Prime5 uint32 = 374761393
)

func xxh32Round(acc, input uint32) uint32 {
	return bits.RotateLeft32(acc+input*xxh32Prime2, 13) * xxh32Prime1
}

func xxh32(data []byte) uint32 {
	n := len(data)
	var h uint32
	if n >= 16 {
		v1, v2 := xxh32Prime1, xxh32Prime2
		v1 += xxh32Prime2
		var v3 uint32
		v4 := v3 - xxh32Prime1
		for ; len(data) >= 16; data = data[16:] {
			v1 = xxh32Round(v1, binary.LittleEndian.Uint32(data))
			v2 = xxh32Round(v2, binary.LittleEndian.Uint32(data[4:]))
			v3 = xxh32Round(v3, binary.LittleEndian.Uint32(data[8:]))
			v4 = xxh32Round(v4, binary.LittleEndian.Uint32(data[12:]))
		}
		h = bits.RotateLeft32(v1, 1) + bits.RotateLeft32(v2, 7) + bits.RotateLeft32(v3, 12) + bits.RotateLeft32(v4, 18)
	} else {
		h = xxh32Prime5
	}
	h += uint32(n)
	for ; len(data) >= 4; data = data[4:] {
		h = bits.RotateLeft32(h+binary.LittleEndian.Uint32(data)*xxh32Prime3, 17) * xxh32Prime4
	}
	for _, b := range data {
		h = bits.RotateLeft32(h+uint32(b)*xxh32Prime5, 11) * xxh32Prime1
	}
	h ^= h >> 15
	h *= xxh32Prime2
	h ^= h >> 13
	h *= xxh32Prime3
	h ^= h >> 16
	return h
}
