package native

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeBankZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(out)
	for name, body := range files {
		w, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

func installRequest(t *testing.T, zipPath string) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]string{"zip_path": zipPath, "name": "bank"})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInstallVoicebankReplacesExistingBank(t *testing.T) {
	voiceDir := t.TempDir()
	old := filepath.Join(voiceDir, "bank")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"oto.ini": "o.wav=お,0,0,0,0,0\n", "old.txt": "old"} {
		if err := os.WriteFile(filepath.Join(old, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	zipPath := filepath.Join(t.TempDir(), "bank.zip")
	writeBankZip(t, zipPath, map[string]string{"oto.ini": "a.wav=あ,0,0,0,0,0\n"})
	engine := newTestEngine(t, Config{VoiceDir: voiceDir})
	result, err := engine.installVoicebank(installRequest(t, zipPath))
	if err != nil {
		t.Fatal(err)
	}
	if listed := result.(map[string]any)["voicebanks"].([]map[string]any); len(listed) != 1 {
		t.Fatalf("listed %d voicebanks after install, want 1", len(listed))
	}
	if _, err := os.Stat(filepath.Join(old, "oto.ini")); err != nil {
		t.Fatalf("new bank not installed: %v", err)
	}
	if installed, err := os.ReadDir(old); err != nil || len(installed) != 1 {
		t.Fatalf("installed bank has %d entries (%v), want only oto.ini", len(installed), err)
	}
	entries, err := os.ReadDir(voiceDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("voice directory has %d entries, want only the bank", len(entries))
	}
}

func TestInstallVoicebankKeepsWholeBank(t *testing.T) {
	const entry = "a.wav=あ,0,0,0,0,0\n"
	for name, files := range map[string]map[string]string{
		"metadata above the pitches": {"character.txt": "name=Bank\n", "A3/oto.ini": entry, "C4/oto.ini": entry},
		"oto.ini beside a subfolder": {"oto.ini": entry, "append/oto.ini": entry},
		"pitches only":               {"A3/oto.ini": entry, "C4/oto.ini": entry},
	} {
		for _, parent := range []string{"", "Bank/"} {
			t.Run(name+" "+parent, func(t *testing.T) {
				archived := map[string]string{}
				for file, body := range files {
					archived[parent+file] = body
				}
				zipPath := filepath.Join(t.TempDir(), "bank.zip")
				writeBankZip(t, zipPath, archived)
				voiceDir := t.TempDir()
				engine := newTestEngine(t, Config{VoiceDir: voiceDir})
				if _, err := engine.installVoicebank(installRequest(t, zipPath)); err != nil {
					t.Fatal(err)
				}
				for file := range files {
					if _, err := os.Stat(filepath.Join(voiceDir, "bank", file)); err != nil {
						t.Error(err)
					}
				}
			})
		}
	}
}

func TestInstallVoicebankRejectsArchiveWithoutVoicebankAndKeepsOldBank(t *testing.T) {
	voiceDir := t.TempDir()
	old := filepath.Join(voiceDir, "bank")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"oto.ini": "o.wav=お,0,0,0,0,0\n", "marker.txt": "old"} {
		if err := os.WriteFile(filepath.Join(old, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	zipPath := filepath.Join(t.TempDir(), "bank.zip")
	writeBankZip(t, zipPath, map[string]string{"readme.txt": "not a voicebank"})
	engine := newTestEngine(t, Config{VoiceDir: voiceDir})
	if _, err := engine.installVoicebank(installRequest(t, zipPath)); err == nil {
		t.Fatal("archive without a voicebank was installed")
	}
	for name, body := range map[string]string{"oto.ini": "o.wav=お,0,0,0,0,0\n", "marker.txt": "old"} {
		got, err := os.ReadFile(filepath.Join(old, name))
		if err != nil || string(got) != body {
			t.Fatalf("old bank lost or changed %s: %q %v", name, got, err)
		}
	}
}

func TestInstallVoicebankEnforcesArchiveLimits(t *testing.T) {
	savedEntries, savedBytes := maxVoicebankArchiveEntries, maxVoicebankArchiveBytes
	t.Cleanup(func() {
		maxVoicebankArchiveEntries, maxVoicebankArchiveBytes = savedEntries, savedBytes
	})
	engine := newTestEngine(t, Config{VoiceDir: t.TempDir()})

	maxVoicebankArchiveEntries = 2
	zipPath := filepath.Join(t.TempDir(), "many.zip")
	writeBankZip(t, zipPath, map[string]string{"oto.ini": "a.wav=あ,0,0,0,0,0\n", "a.txt": "a", "b.txt": "b"})
	if _, err := engine.installVoicebank(installRequest(t, zipPath)); err == nil || !strings.Contains(err.Error(), "too many entries") {
		t.Fatalf("entry limit error = %v", err)
	}

	maxVoicebankArchiveEntries = 20000
	maxVoicebankArchiveBytes = 8
	zipPath = filepath.Join(t.TempDir(), "large.zip")
	writeBankZip(t, zipPath, map[string]string{"oto.ini": "a.wav=あ,0,0,0,0,0\n"})
	if _, err := engine.installVoicebank(installRequest(t, zipPath)); err == nil || !strings.Contains(err.Error(), "byte limit") {
		t.Fatalf("size limit error = %v", err)
	}
}

func TestExtractZipEntryLimitsActualExpansion(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "spoofed.zip")
	writeBankZip(t, zipPath, map[string]string{"big.txt": strings.Repeat("x", 20)})
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	file := archive.File[0]
	file.UncompressedSize64 = 1
	destination := filepath.Join(t.TempDir(), "big.txt")
	if _, err := extractZipEntry(file, destination, 10); err == nil {
		t.Fatal("entry larger than the remaining limit was extracted")
	}
	if _, err := os.Stat(destination); err == nil {
		t.Fatal("partially extracted file was left behind")
	}
}

func TestInstallVoicebankKeepsOldBankWhenItCannotBeMoved(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("an open file blocks moving its folder only on Windows")
	}
	voiceDir := t.TempDir()
	old := filepath.Join(voiceDir, "bank")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(old, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	held, err := os.Open(filepath.Join(old, "b.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	zipPath := filepath.Join(t.TempDir(), "bank.zip")
	writeBankZip(t, zipPath, map[string]string{"oto.ini": "a.wav=あ,0,0,0,0,0\n"})
	engine := newTestEngine(t, Config{VoiceDir: voiceDir})
	if _, err := engine.installVoicebank(installRequest(t, zipPath)); err == nil {
		t.Fatal("install succeeded while the old bank was in use")
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(old, name)); err != nil {
			t.Fatalf("old bank lost %s: %v", name, err)
		}
	}
}
