package native

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/yh2237/UtauTTS/internal/openutau"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func TestExportUstxKeepsSavedPitchWithoutModelResources(t *testing.T) {
	engine := newTestEngine(t, Config{VoiceDir: t.TempDir()})
	outputPath := filepath.Join(t.TempDir(), "out.ustx")
	request, err := json.Marshal(map[string]any{
		"output_path": outputPath,
		"project": map[string]any{
			"format": "utautts-project", "format_version": 8,
			"utterances": []any{map[string]any{
				"text": "あ", "voicebank_id": "bank", "tone": "C4",
				"model_id": "unavailable-model", "apply_pitch": true,
				"automatic_frame_ms": 10, "automatic_frame_pitch": []float64{0, 100, 0},
				"manual_pitch_edited": true, "pitch_frames": []float64{0, 20, 0},
				"analysis_cache": map[string]any{
					"reading": "ア", "morae": []any{map[string]any{"mora": "あ"}},
				},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Call("exportUstx", request); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var got openutau.USTXProject
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	note := got.VoiceParts[0].Notes[0]
	peak := 0.0
	for _, point := range note.Pitch.Data {
		peak = max(peak, point.Y)
	}
	if note.Tone != 60 || peak < 11 || peak > 12 {
		t.Fatalf("saved pitch and frame edit were not exported: tone %d points %+v", note.Tone, note.Pitch.Data)
	}
}

func TestExportUstxUsesSynthesisRequests(t *testing.T) {
	root := t.TempDir()
	bankDir := filepath.Join(root, "bank")
	if err := os.Mkdir(bankDir, 0755); err != nil {
		t.Fatal(err)
	}
	samples := make([]int16, 400)
	for index := range samples {
		samples[index] = 4000
	}
	if err := wavfile.Write(filepath.Join(bankDir, "a.wav"), &wav.PCM{SampleRate: 1000, Channels: 1, Data: samples}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bankDir, "oto.ini"), []byte("a.wav=- あ,0,0,0,0,0\na.wav=a い,0,0,0,0,0\n"), 0644); err != nil {
		t.Fatal(err)
	}
	engine := newTestEngine(t, Config{VoiceDir: root})
	outputPath := filepath.Join(t.TempDir(), "out.ustx")
	synthesis := map[string]any{
		"kana": "あい", "method": "waveform-synthesis", "language": "ja", "voicebank_id": "bank",
		"tone": "D4", "mora_duration_ms": 100,
		"unit_overrides": []any{map[string]any{"position": 1, "role": "mora", "resampler_volume": 80}},
	}
	request, err := json.Marshal(map[string]any{
		"output_path": outputPath,
		"project": map[string]any{
			"format": "utautts-project", "format_version": 10,
			"utterances": []any{
				map[string]any{"text": "あい", "voicebank_id": "bank", "tone": "D4"},
				map[string]any{
					"text": "あ", "voicebank_id": "bank", "tone": "C4", "method": "waveform-synthesis",
					"analysis_cache": map[string]any{"reading": "ア", "morae": []any{map[string]any{"mora": "あ"}}},
				},
				map[string]any{
					"text": "hi", "voicebank_id": "bank", "tone": "C4", "language": "en", "method": "reference-matching",
					"analysis_cache": map[string]any{"reading": "hi", "morae": []any{map[string]any{"mora": "hi"}}},
				},
			},
		},
		"requests": []any{
			synthesis,
			map[string]any{"kana": "あ", "method": "waveform-synthesis", "language": "ja", "voicebank_id": "missing"},
			map[string]any{"text": "hi", "method": "reference-matching", "language": "en", "voicebank_id": "bank"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Call("exportUstx", request); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var got openutau.USTXProject
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Tracks) != 2 || got.Tracks[0].Phonemizer != "OpenUtau.Plugin.Builtin.JapaneseVCVPhonemizer" || got.Tracks[1].Phonemizer != "OpenUtau.Core.DefaultPhonemizer" {
		t.Fatalf("tracks = %+v", got.Tracks)
	}
	notes := got.VoiceParts[0].Notes
	if len(notes) != 2 || notes[0].Lyric != "あ" || notes[1].Lyric != "い" || notes[0].Tone != 62 || notes[1].Tone != 62 {
		t.Fatalf("synthesized notes = %+v", notes)
	}
	if len(notes[1].PhonemeExpressions) != 1 {
		t.Fatalf("volume was not exported: %+v", notes[1].PhonemeExpressions)
	}
	if len(got.VoiceParts) != 2 {
		t.Fatalf("voice parts = %d, want 2 without the reference matching card", len(got.VoiceParts))
	}
	if other := got.VoiceParts[1].Notes; len(other) != 1 || other[0].Tone != 60 {
		t.Fatalf("utterance whose synthesis failed = %+v", got.VoiceParts[1].Notes)
	}
}

func TestExportUstxAnalyzesUtteranceWithoutMorae(t *testing.T) {
	engine := newTestEngine(t, Config{VoiceDir: t.TempDir()})
	outputPath := filepath.Join(t.TempDir(), "out.ustx")
	request, err := json.Marshal(map[string]any{
		"output_path": outputPath,
		"project": map[string]any{
			"format": "utautts-project", "format_version": 8,
			"utterances": []any{map[string]any{
				"voicebank_id": "bank", "tone": "C4", "language": "ja", "method": "waveform-synthesis",
				"mora_duration_ms": 120, "pause_duration_ms": 180,
				"analysis_cache": map[string]any{"reading": "アカ"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Call("exportUstx", request); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var got openutau.USTXProject
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.VoiceParts) != 1 || len(got.VoiceParts[0].Notes) != 2 {
		t.Fatalf("reading was not analyzed into notes: %+v", got.VoiceParts)
	}
}
