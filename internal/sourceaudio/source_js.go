//go:build js

package sourceaudio

import "github.com/yh2237/audiodsp/wav"

// WebAssembly版はWAVだけを読み込む。非WAVデコーダはjs/wasm向けのsyscallを持たない。
func readSourcePCM(path string) (*wav.PCM, error) {
	return readWavFile(path)
}
