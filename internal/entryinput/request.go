// Package entryinputは既存入口の互換規則を保って入力を変換する。
// 公開APIの厳密検証はルートパッケージが担当する。
package entryinput

import (
	utautts "github.com/yh2237/UtauTTS"
	"github.com/yh2237/UtauTTS/internal/synth"
)

func Apply(request utautts.Request, input synth.Request) synth.Request {
	input = synth.ApplyCommonOptions(input, synth.CommonOptions(request.Options))
	input.Text, input.Reading = request.Text, request.Reading
	input.Language, input.Phonemizer = request.Language, request.Phonemizer
	input.VoicebankID, input.ModelID = request.VoicebankID, request.ModelID
	input.Tone, input.Color = request.Tone, request.Color
	input.Method = request.Method
	input.Renderer, input.Resampler, input.Wavtool, input.Flags = request.Renderer, request.Resampler, request.Wavtool, request.Flags
	input.Dictionary = make([]synth.DictionaryEntry, len(request.Dictionary))
	for i, entry := range request.Dictionary {
		input.Dictionary[i] = synth.DictionaryEntry{Surface: entry.Surface, Reading: entry.Reading}
	}
	// 共通設定を含め、mapの値を型付き互換フィールドより優先する。
	input.Settings = request.Settings
	return input
}
