package voicebank

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func TestLoadMergesNestedOtoFiles(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "power")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "oto.ini"), "a.wav=あ,0,0,0,0,0\nshared.wav=共通,0,0,0,0,0\n")
	write(t, filepath.Join(sub, "OTO.INI"), "i.wav=い,0,0,0,0,0\nshared2.wav=共通,0,0,0,0,0\ninvalid\n")

	bank, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(bank.OtoFiles) != 2 {
		t.Fatalf("oto files = %v", bank.OtoFiles)
	}
	if bank.EntryCount() != 4 {
		t.Fatalf("entry count = %d", bank.EntryCount())
	}
	if len(bank.Entries["共通"]) != 2 {
		t.Fatalf("duplicate alias entries = %d", len(bank.Entries["共通"]))
	}
	if got, want := bank.Aliases(), []string{"あ", "い", "共通"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("aliases = %v, want %v", got, want)
	}
	if len(bank.Diagnostics) != 1 || bank.Diagnostics[0].Line != 3 {
		t.Fatalf("diagnostics = %+v", bank.Diagnostics)
	}
}

func TestSourcePathWithinRejectsSymlinkOutsideVoicebank(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "bank")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.wav")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "linked.wav")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	if newSourcePathValidator(root).within(link) {
		t.Fatal("source symlink outside voicebank was accepted")
	}
}

func TestLoadAcceptsOtoPath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "oto.ini")
	write(t, path, "a.wav=あ,0,0,0,0,0\n")
	write(t, filepath.Join(root, "a.wav"), "")
	bank, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if bank.Root != root || bank.EntryCount() != 1 {
		t.Fatalf("bank = %+v", bank)
	}
}

func TestLoadRejectsDirectoryWithoutOto(t *testing.T) {
	_, err := Load(t.TempDir())
	if !errors.Is(err, ErrNoOto) {
		t.Fatalf("error = %v", err)
	}
}

func TestLoadRejectsOtoSourceOutsideVoicebank(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "bank")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "oto.ini"), "../outside.wav=alias,0,0,0,0,0\n")
	if _, err := Load(root); err == nil {
		t.Fatal("accepted oto source outside voicebank root")
	}
}

func TestLoadSkipsGarbledOtoSource(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.wav"), "")
	write(t, filepath.Join(root, "oto.ini"), "a.wav=- a,0,0,0,0,0\n_\x00b.wav=_b,0,0,0,0,0\n")
	bank, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(bank.Entries["- a"]) != 1 {
		t.Fatalf("entries = %+v", bank.Entries)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSkipsCorruptNestedOto(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "demo")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "oto.ini"), "a.wav=あ,0,0,0,0,0\n")
	write(t, filepath.Join(root, "a.wav"), "")
	if err := os.WriteFile(filepath.Join(sub, "oto.ini"), []byte{0xff, 0xfe, 'a'}, 0o644); err != nil {
		t.Fatal(err)
	}
	bank, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(bank.Entries["あ"]) != 1 || len(bank.Diagnostics) != 1 || bank.Diagnostics[0].Path != filepath.Join(sub, "oto.ini") {
		t.Fatalf("entries=%+v diagnostics=%+v", bank.Entries, bank.Diagnostics)
	}
}

func TestLoadKeepsWrapperMetadataWithCharacterYML(t *testing.T) {
	wrapper := t.TempDir()
	inner := filepath.Join(wrapper, "bank")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wrapper, "character.yml"), "subbanks:\n- color: power\n  suffix: _P\n  tone_ranges: [C3-C5]\n")
	write(t, filepath.Join(inner, "oto.ini"), "a.wav=あ,0,0,0,0,0\n")
	bank, err := Load(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if bank.Root != wrapper || len(bank.Subbanks) != 1 || bank.Subbanks[0].Suffix != "_P" {
		t.Fatalf("root=%s subbanks=%+v", bank.Root, bank.Subbanks)
	}
}

func TestLoadRejectsWindowsJunctionOutsideVoicebank(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows junction test")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "bank")
	outside := filepath.Join(parent, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(outside, "a.wav"), "outside")
	link := filepath.Join(root, "link")
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Skipf("junction unavailable: %v %s", err, output)
	}
	write(t, filepath.Join(root, "oto.ini"), "link\\a.wav=あ,0,0,0,0,0\n")
	if _, err := Load(root); err == nil {
		t.Fatal("accepted oto source behind a junction outside the voicebank")
	}
	validator := newSourcePathValidator(root)
	defer validator.close()
	if validator.within(filepath.Join(link, "a.wav")) {
		t.Fatal("validator accepted a junction path outside the voicebank")
	}
}

func TestEntryValidationRejectsLowSampleRate(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "low.wav")
	if err := wavfile.Write(path, &wav.PCM{SampleRate: 4000, Channels: 1, Data: make([]int16, 4000)}); err != nil {
		t.Fatal(err)
	}
	bank := &Bank{Root: root}
	if validation := bank.validateEntry(oto.Entry{Filename: path, OtoPath: "oto.ini"}); validation.Status != "unusable" || validation.Reason != "wav-sample-rate: 4000" {
		t.Fatalf("validation = %+v", validation)
	}
}

func TestEntryValidationRejectsExtremeOtoValues(t *testing.T) {
	bank := &Bank{Root: t.TempDir()}
	for _, entry := range []oto.Entry{
		{Filename: "a.wav", OtoPath: "oto.ini", Fixed: 1e300},
		{Filename: "a.wav", OtoPath: "oto.ini", Preutterance: -1e308},
		{Filename: "a.wav", OtoPath: "oto.ini", Overlap: 2e9},
	} {
		if validation := bank.validateEntry(entry); validation.Status != "unusable" {
			t.Fatalf("validation(%+v) = %+v", entry, validation)
		}
	}
}

func TestExplicitMainAliasKindsStayAlignedAfterSkippingEmptyNames(t *testing.T) {
	candidates := explicitMainAliasCandidates([]string{"", "- ni"}, []string{"cv", "vcv"}, nil, "ni")
	if len(candidates) != 1 || candidates[0].name != "- ni" || candidates[0].kind != AliasVCV || candidates[0].tier != 1 {
		t.Fatalf("candidates = %+v", candidates)
	}
}

func TestLoadUsesTheBankInsideAWrapperFolder(t *testing.T) {
	wrapper := t.TempDir()
	inner := filepath.Join(wrapper, "bank")
	pitch := filepath.Join(inner, "high")
	if err := os.MkdirAll(pitch, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(inner, "character.txt"), "name=bank\n")
	write(t, filepath.Join(inner, "prefix.map"), "C4\t\t高\n")
	write(t, filepath.Join(pitch, "oto.ini"), "a.wav=あ高,0,0,0,0,0\n")
	bank, err := Load(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if bank.Root != inner {
		t.Fatalf("root = %s, want %s", bank.Root, inner)
	}
	if affix, ok := bank.AffixForTone("C4"); !ok || affix.Suffix != "高" {
		t.Fatalf("prefix.map inside the wrapper was not read: %+v %v", affix, ok)
	}
}

func TestFilenameAliases(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "oto.ini"), "a.wav=あ,50,30,0,20,10\na.wav=い,5,15,0,12,4\nb.wav=explicit,0,0,0,0,0\n")
	for _, name := range []string{"a.wav", "extra.wav", "explicit.wav"} {
		write(t, filepath.Join(root, name), "{}")
	}
	bank, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(bank.Entries["extra"]) != 1 || len(bank.Entries["explicit"]) != 1 || len(bank.Entries["a"]) != 0 {
		t.Fatal(bank.Aliases())
	}
	write(t, filepath.Join(root, "character.yaml"), "use_filename_as_alias: true\n")
	bank, err = Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if a := bank.Entries["a"]; len(a) != 1 || a[0].Offset != 5 || a[0].Preutterance != 12 || a[0].Alias != "a" {
		t.Fatal(a)
	}
}
