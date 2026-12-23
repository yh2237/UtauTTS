package reference

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yh2237/UtauIDX/speechpool"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func touch(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReferenceRecordingsCarryRawRegions(t *testing.T) {
	dir := t.TempDir()
	a, i := touch(t, filepath.Join(dir, "a.wav")), touch(t, filepath.Join(dir, "i.wav"))
	bank := &voicebank.Bank{Entries: map[string][]oto.Entry{
		"a":  {{Filename: a, Alias: "a", Offset: 20, Blank: -80}},
		"ka": {{Filename: a, Alias: "ka", Offset: 120, Blank: 40}},
		"i":  {{Filename: i, Alias: "i", Offset: 30, Blank: -100}},
		"v":  {{Filename: filepath.Join(dir, "missing.wav"), Alias: "v"}},
	}}
	want := []speechpool.Entry{
		{Path: a, Layer: speechpool.LayerRaw, Regions: []speechpool.Region{{Offset: 20, Blank: -80}, {Offset: 120, Blank: 40}}},
		{Path: i, Layer: speechpool.LayerRaw, Regions: []speechpool.Region{{Offset: 30, Blank: -100}}},
	}
	got := referenceRecordings(bank, "", "")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recordings = %+v, want %+v", got, want)
	}
}

func TestReferenceRecordingsFollowToneViaPrefixMap(t *testing.T) {
	dir := t.TempDir()
	low, high := touch(t, filepath.Join(dir, "B3", "a.wav")), touch(t, filepath.Join(dir, "D#4", "a.wav"))
	bank := &voicebank.Bank{
		Entries: map[string][]oto.Entry{
			"あ_B3":  {{Filename: low, Alias: "あ_B3", Offset: 10, Blank: -50}},
			"あ_D#4": {{Filename: high, Alias: "あ_D#4", Offset: 15, Blank: -60}},
		},
		PrefixMap: map[string]voicebank.Affix{
			"C4":  {Suffix: "_B3"},
			"D#4": {Suffix: "_D#4"},
		},
	}
	if got := referenceRecordings(bank, "", ""); len(got) != 1 || got[0].Path != low {
		t.Fatalf("default tone recordings = %+v", got)
	}
	if got := referenceRecordings(bank, "D#4", ""); len(got) != 1 || got[0].Path != high {
		t.Fatalf("D#4 recordings = %+v", got)
	}
}
