//go:build !js

package sourceaudio

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func writeTestAIFF(t *testing.T, path string) {
	t.Helper()
	var body bytes.Buffer
	body.WriteString("AIFF")
	comm := make([]byte, 18)
	binary.BigEndian.PutUint16(comm[0:], 1)
	binary.BigEndian.PutUint32(comm[2:], 400)
	binary.BigEndian.PutUint16(comm[6:], 16)
	copy(comm[8:], []byte{0x40, 0x0e, 0xac, 0x44, 0, 0, 0, 0, 0, 0})
	body.WriteString("COMM")
	_ = binary.Write(&body, binary.BigEndian, uint32(len(comm)))
	body.Write(comm)
	body.WriteString("SSND")
	_ = binary.Write(&body, binary.BigEndian, uint32(8+800))
	_ = binary.Write(&body, binary.BigEndian, uint32(0))
	_ = binary.Write(&body, binary.BigEndian, uint32(0))
	for value := int16(-200); value < 200; value++ {
		_ = binary.Write(&body, binary.BigEndian, value)
	}
	var file bytes.Buffer
	file.WriteString("FORM")
	_ = binary.Write(&file, binary.BigEndian, uint32(body.Len()))
	file.Write(body.Bytes())
	if err := os.WriteFile(path, file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadWavDecodesNonWAVSource(t *testing.T) {
	Clear()
	t.Cleanup(Clear)
	path := filepath.Join(t.TempDir(), "source.aiff")
	writeTestAIFF(t, path)
	pcm, err := ReadWav(path)
	if err != nil {
		t.Fatal(err)
	}
	if pcm.SampleRate != 44100 || pcm.Channels != 1 || len(pcm.Data) != 400 {
		t.Fatalf("pcm = %d Hz, %d ch, %d samples", pcm.SampleRate, pcm.Channels, len(pcm.Data))
	}
}
