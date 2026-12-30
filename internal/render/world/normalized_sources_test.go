package world

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func TestNormalizeWorldSourcesWritesOncePerSource(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.wav")
	if err := wavfile.Write(source, &wav.PCM{SampleRate: 16000, Channels: 1, Data: make([]int16, 1600)}); err != nil {
		t.Fatal(err)
	}
	var sources resampledSources
	defer sources.remove()
	cache := base.NewSourceCache()
	phrase := &base.WorldPhrase{RenderPhrase: &base.RenderPhrase{
		Phones: []base.RenderPhone{{Path: source}, {Path: source}, {Path: "missing", Silent: true}}},
		Cache: &cache, SampleRate: 44100,
	}
	normalized, err := sources.normalize(phrase)
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(sources.directory)
	if err != nil || len(files) != 1 || len(normalized) != 1 {
		t.Fatalf("files=%v, normalized=%v, err=%v", files, normalized, err)
	}
	pcm, err := wav.ReadFile(normalized[source])
	if err != nil || pcm.SampleRate != 44100 || len(pcm.Data) != 4410 {
		t.Fatalf("pcm=%v, err=%v", pcm, err)
	}
	phrase.SampleRate = 16000
	unchanged, err := sources.normalize(phrase)
	if err != nil || len(unchanged) != 0 {
		t.Fatalf("same-rate sources=%v, err=%v", unchanged, err)
	}
}
