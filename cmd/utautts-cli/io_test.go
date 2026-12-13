package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/openutau"
	"github.com/yh2237/UtauTTS/internal/runtimepath"
	"github.com/yh2237/audiodsp/wav"
	"gopkg.in/yaml.v3"
)

func synthesisArgs(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	var audio bytes.Buffer
	samples := make([]int16, 8000)
	for i := range samples {
		samples[i] = 2000
	}
	if err := wav.Encode(&audio, &wav.PCM{SampleRate: 16000, Channels: 1, Data: samples}); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"a.wav":   audio.Bytes(),
		"oto.ini": []byte("a.wav=あ,0,40,0,60,30\n"),
		// doctorが探すWORLDのライブラリ。合成はテスト用の描画で行う。
		filepath.Join("runtime", runtimepath.LibraryName("utautts-world-engine")): []byte("fixture"),
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	return []string{"--voicebank", root, "--model-dir", root, "--prosody", "none", "--method", "waveform-synthesis", "--apply-pitch=false"}
}

func TestCLIPipeMatchesFileOutput(t *testing.T) {
	args := synthesisArgs(t)
	path := filepath.Join(t.TempDir(), "speech.wav")
	readingPath := filepath.Join(t.TempDir(), "reading.txt")
	if err := os.WriteFile(readingPath, []byte("あ\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := runCLI(append(args, "--text", "い", "--reading-file", readingPath, "--out", path, "--write-text"), strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	baseline, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout.String(), "wrote ") {
		t.Fatalf("file summary = %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "warning: reading takes precedence over text") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	text, err := os.ReadFile(strings.TrimSuffix(path, ".wav") + ".txt")
	if err != nil || string(text) != "い\n" {
		t.Fatalf("text sidecar = %q, %v", text, err)
	}
	stdout.Reset()
	stderr.Reset()
	if err := runCLI(append(args, "--text-file", "-", "--out", "-"), strings.NewReader("\ufeffあ\r\n"), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), baseline) || !strings.HasPrefix(stderr.String(), "wrote - ") {
		t.Fatalf("pipe output differs or summary is missing: stdout=%d bytes, stderr=%q", stdout.Len(), stderr.String())
	}
}

func TestCLIRejectsInvalidStreamInputs(t *testing.T) {
	for _, test := range []struct {
		name, stdin, message string
		args                 []string
	}{
		{"conflicting text", "", "conflicts", []string{"--text", "", "--text-file", "-"}},
		{"two stdin consumers", "", "only one input", []string{"--text-file", "-", "--reading-file", "-"}},
		{"sidecar with stdout", "", "WAV file path", []string{"--reading", "あ", "--write-lab"}},
		{"empty stdin", " \r\n", "input is empty", []string{"--text-file", "-"}},
		{"oversized stdin", strings.Repeat("a", maxUtteranceBytes+1), "limited", []string{"--text-file", "-"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := append([]string{"--voicebank", t.TempDir(), "--out", "-"}, test.args...)
			err := runCLI(args, strings.NewReader(test.stdin), &stdout, &stderr)
			if err == nil || !strings.Contains(err.Error(), test.message) || stdout.Len() != 0 {
				t.Fatalf("invalid input: error=%v, stdout=%q", err, stdout.String())
			}
		})
	}
}

func TestCLIWritesUSTXFromSynthesis(t *testing.T) {
	args := synthesisArgs(t)
	// 連続音の原音で合成したときだけ、OpenUtauの連続音の音素化を選ぶ。
	if err := os.WriteFile("oto.ini", []byte("a.wav=- あ,0,40,0,60,30\na.wav=a あ,0,40,0,60,30\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ustxPath := filepath.Join(t.TempDir(), "speech.ustx")
	if err := runCLI(append(args, "--reading", "ああ", "--tone", "E4", "--out", filepath.Join(t.TempDir(), "speech.wav"), "--ustx-out", ustxPath), strings.NewReader(""), io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ustxPath)
	if err != nil {
		t.Fatal(err)
	}
	var project openutau.USTXProject
	if err := yaml.Unmarshal(data, &project); err != nil {
		t.Fatal(err)
	}
	if project.Tracks[0].Phonemizer != "OpenUtau.Plugin.Builtin.JapaneseVCVPhonemizer" {
		t.Fatalf("phonemizer = %q", project.Tracks[0].Phonemizer)
	}
	notes := project.VoiceParts[0].Notes
	if len(notes) != 2 || notes[0].Tone != 64 || notes[1].Tone != 64 || !notes[1].Pitch.SnapFirst {
		t.Fatalf("notes = %+v", notes)
	}
}

func TestCLIRejectsUSTXFromReferenceMatching(t *testing.T) {
	ustxPath := filepath.Join(t.TempDir(), "speech.ustx")
	args := append(synthesisArgs(t), "--reading", "あ", "--method", "reference-matching", "--out", filepath.Join(t.TempDir(), "speech.wav"), "--ustx-out", ustxPath)
	if err := runCLI(args, strings.NewReader(""), io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "--ustx-out") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(ustxPath); !os.IsNotExist(err) {
		t.Fatalf("USTX was written: %v", err)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestCLIOutputFailures(t *testing.T) {
	args := append(synthesisArgs(t), "--reading", "あ", "--out", "-")
	want := errors.New("closed output pipe")
	if err := runCLI(args, strings.NewReader(""), failingWriter{want}, io.Discard); !errors.Is(err, want) {
		t.Fatalf("WAV writer failure = %v", err)
	}
	var stdout bytes.Buffer
	missingPlan := filepath.Join(t.TempDir(), "missing", "plan.json")
	if err := runCLI(append(args, "--plan-out", missingPlan), strings.NewReader(""), &stdout, io.Discard); err == nil || stdout.Len() != 0 {
		t.Fatalf("failed auxiliary output: error=%v, stdout=%d bytes", err, stdout.Len())
	}
}
