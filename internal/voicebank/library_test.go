package voicebank

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLibraryReloadsAndResolvesStableVoicebankIDs(t *testing.T) {
	root := t.TempDir()
	addBank := func(parent string) string {
		t.Helper()
		bank := filepath.Join(root, parent, "Voice")
		if err := os.MkdirAll(bank, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bank, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return bank
	}
	bank := addBank("first")
	library := NewLibrary(root)
	if err := library.Reload(); err != nil {
		t.Fatal(err)
	}
	items := library.List()
	if len(items) != 1 || items[0].ID == "" {
		t.Fatalf("library items = %#v", items)
	}
	resolved, ok := library.Resolve("")
	if !ok || resolved.Path != bank {
		t.Fatalf("default resolution = %#v, %v", resolved, ok)
	}
	other := addBank("second")
	if err := library.Reload(); err != nil {
		t.Fatal(err)
	}
	if items := library.List(); len(items) != 2 {
		t.Fatalf("same-name banks after reload = %#v", items)
	}
	resolved, ok = library.Resolve(items[0].ID)
	if !ok || resolved.Path != bank {
		t.Fatalf("original ID resolved to %#v, want %s", resolved, bank)
	}
	resolved, ok = library.Resolve("second/Voice")
	if !ok || resolved.Path != other {
		t.Fatalf("new ID resolved to %#v, want %s", resolved, other)
	}
}
