package voicebank

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/text/encoding/japanese"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func writeShiftJIS(t *testing.T, path, content string) {
	t.Helper()
	data, err := japanese.ShiftJIS.NewEncoder().Bytes([]byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadShiftJISOtoAndRecognizeToneSuffixedAliases(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"_あ_A3.wav", "_い_A3.wav"} {
		write(t, filepath.Join(root, name), "")
	}
	writeShiftJIS(t, filepath.Join(root, "oto.ini"),
		"_あ_A3.wav=- あA3,0,0,0,0,0\n"+
			"_あ_A3.wav=a あA3,0,0,0,0,0\n"+
			"_い_A3.wav=i kA3,0,0,0,0,0\n"+
			"_い_A3.wav=i sA3,0,0,0,0,0\n")
	writeShiftJIS(t, filepath.Join(root, "prefix.map"), "A3\t\t_A3\n")

	bank, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"- あA3", "a あA3", "i kA3", "i sA3"} {
		if len(bank.Entries[alias]) != 1 {
			t.Fatalf("missing alias %q: %v", alias, bank.Aliases())
		}
	}
	capabilities := bank.AliasCapabilities()
	if capabilities.InitialAliases != 1 || capabilities.ContextVCV != 1 || capabilities.Counts[AliasVC] != 2 {
		t.Fatalf("capabilities = %+v", capabilities)
	}
	if got, ok := bank.AffixForTone("A3"); !ok || got.Suffix != "_A3" {
		t.Fatalf("affix = %+v, %v", got, ok)
	}
}

func TestLoadedCharacterYAMLSubbanksSelectAliases(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"normal.wav", "power.wav"} {
		write(t, filepath.Join(root, name), "")
	}
	write(t, filepath.Join(root, "oto.ini"), "normal.wav=あ C4,0,0,0,0,0\npower.wav=あ P,0,0,0,0,0\n")
	write(t, filepath.Join(root, "character.yaml"), `subbanks:
- color: ""
  prefix: ""
  suffix: " C4"
  tone_ranges:
  - B3-B4
- color: power
  prefix: ""
  suffix: " P"
  tone_ranges: [C3-C5]
`)

	bank, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	morae, err := linguistics.ParseKana("あ")
	if err != nil {
		t.Fatal(err)
	}
	normal, err := bank.ResolveWithConfig(morae, ResolveConfig{Tone: "C4", MetadataOnly: true})
	if err != nil || len(normal) != 1 || normal[0].Alias != "あ C4" || normal[0].SubbankID != "subbank-0" {
		t.Fatalf("normal selection = %+v, %v", normal, err)
	}
	power, err := bank.ResolveWithConfig(morae, ResolveConfig{Tone: "C4", Color: "power", MetadataOnly: true})
	if err != nil || len(power) != 1 || power[0].Alias != "あ P" || power[0].Color != "power" {
		t.Fatalf("power selection = %+v, %v", power, err)
	}
}

func TestLoadCorruptRootOtoFails(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte{0xff, 0xfe, 'a'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("corrupt root oto.ini was accepted")
	}
}
