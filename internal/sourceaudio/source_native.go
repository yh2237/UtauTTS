//go:build !js

package sourceaudio

import (
	"path/filepath"
	"strings"

	"github.com/yh2237/audiodsp/audio"
	"github.com/yh2237/audiodsp/wav"
)

func readSourcePCM(path string) (*wav.PCM, error) {
	pcm, err := readWavFile(path)
	if err == nil || strings.EqualFold(filepath.Ext(path), ".wav") {
		return pcm, err
	}
	return audio.ReadFile(path)
}
