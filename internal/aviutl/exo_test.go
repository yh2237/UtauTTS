package aviutl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/transform"

	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func writeWAV(t *testing.T, path string, sampleRate int, samples int) {
	t.Helper()
	data := make([]int16, samples)
	for index := range data {
		data[index] = 1000
	}
	if err := wavfile.Write(path, &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: data}); err != nil {
		t.Fatal(err)
	}
}

func TestWriteExoMatchesAviUtlAudioLayout(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "001_あ.wav")
	second := filepath.Join(dir, "002_い.wav")
	writeWAV(t, first, 1000, 1000)
	writeWAV(t, second, 1000, 2000)

	for _, tc := range []struct {
		rate       int
		header     string
		firstClip  string
		secondClip string
	}{
		{30, "rate=30\nscale=1\nlength=90\n", "start=1\nend=30\n", "start=31\nend=90\n"},
		{60, "rate=60\nscale=1\nlength=180\n", "start=1\nend=60\n", "start=61\nend=180\n"},
	} {
		t.Run(fmt.Sprintf("%dfps", tc.rate), func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "utautts.exo")
			if err := WriteExo(output, []string{first, second}, tc.rate); err != nil {
				t.Fatal(err)
			}

			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			decoded, _, err := transform.Bytes(japanese.ShiftJIS.NewDecoder(), data)
			if err != nil {
				t.Fatalf("exo is not Shift_JIS: %v", err)
			}
			content := string(decoded)

			want := "[exedit]\nwidth=1920\nheight=1080\n" + tc.header + "audio_rate=48000\naudio_ch=2\n" +
				"[0]\n" + tc.firstClip + "layer=1\noverlay=1\naudio=1\n" +
				"[0.0]\n_name=音声ファイル\n再生位置=0.00\n再生速度=100.0\nループ再生=0\n動画ファイルと連携=0\nfile=" + toExoPath(first) + "\n" +
				"[0.1]\n_name=標準再生\n音量=100.0\n左右=0.0\n" +
				"[1]\n" + tc.secondClip + "layer=1\noverlay=1\naudio=1\n" +
				"[1.0]\n_name=音声ファイル\n再生位置=0.00\n再生速度=100.0\nループ再生=0\n動画ファイルと連携=0\nfile=" + toExoPath(second) + "\n" +
				"[1.1]\n_name=標準再生\n音量=100.0\n左右=0.0\n"
			if content != want {
				t.Fatalf("exo layout mismatch:\n--- got ---\n%s\n--- want ---\n%s", content, want)
			}
		})
	}
}

func TestWriteExoKeepsPartialLastFrame(t *testing.T) {
	dir := t.TempDir()
	clip, output := filepath.Join(dir, "clip.wav"), filepath.Join(dir, "utautts.exo")
	writeWAV(t, clip, 1000, 1001)
	if err := WriteExo(output, []string{clip}, 30); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "start=1\nend=31\n") {
		t.Fatalf("clip was cut at a frame boundary:\n%s", data)
	}
}

func TestWriteExoRejectsEmptyListAndBadRate(t *testing.T) {
	output := filepath.Join(t.TempDir(), "utautts.exo")
	if err := WriteExo(output, nil, 60); err == nil {
		t.Fatal("empty clip list was accepted")
	}
	if err := WriteExo(output, []string{"a.wav"}, 0); err == nil {
		t.Fatal("zero frame rate was accepted")
	}
	if err := WriteExo(output, []string{"a.wav"}, 300); err == nil {
		t.Fatal("excessive frame rate was accepted")
	}
}

func BenchmarkWriteExo(b *testing.B) {
	dir := b.TempDir()
	data := make([]int16, 48000*10)
	paths := make([]string, 10)
	for i := range paths {
		p := filepath.Join(dir, fmt.Sprintf("%03d.wav", i))
		if err := wavfile.Write(p, &wav.PCM{SampleRate: 48000, Channels: 1, Data: data}); err != nil {
			b.Fatal(err)
		}
		paths[i] = p
	}
	out := filepath.Join(dir, "out.exo")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := WriteExo(out, paths, 60); err != nil {
			b.Fatal(err)
		}
	}
}
