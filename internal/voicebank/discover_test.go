package voicebank

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

const testOtoLine = "a.wav=あ,0,0,0,0,0\n"

func writeBankFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDiscover(t *testing.T) {
	type found struct{ path, name string }
	for _, test := range []struct {
		name  string
		files map[string]string
		want  []found
	}{
		{"voicebank root", map[string]string{"oto.ini": testOtoLine}, []found{{".", ""}}},
		{"metadata name and sort", map[string]string{
			"second/oto.ini": testOtoLine, "second/character.txt": "name=乙\n",
			"first/oto.ini": testOtoLine, "first/character.txt": "name=甲\n",
			"not-a-bank/readme.txt": "",
		}, []found{{"second", "乙"}, {"first", "甲"}}},
		{"one wrapper", map[string]string{
			"bundle/bundle/oto.ini": testOtoLine, "bundle/bundle/character.txt": "name=二重ルート音源\n",
		}, []found{{"bundle/bundle", "二重ルート音源"}}},
		{"metadata root inside two wrappers", map[string]string{
			"archive/voice-library/character.txt":   "name=Test English\n",
			"archive/voice-library/english/oto.ini": "a.wav=- h@,0,0,0,0,0\n",
		}, []found{{"archive/voice-library", "Test English"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			writeBankFiles(t, root, test.files)
			got, err := Discover(root)
			if err != nil || len(got) != len(test.want) {
				t.Fatalf("Discover() = %#v, %v", got, err)
			}
			for i, want := range test.want {
				if got[i].Path != filepath.Join(root, filepath.FromSlash(want.path)) || (want.name != "" && got[i].Name != want.name) {
					t.Fatalf("voicebank %d = %#v, want %v", i, got[i], want)
				}
			}
		})
	}
}

func TestInspectFindsSafeImageAndPresentationText(t *testing.T) {
	root := t.TempDir()
	character, _ := japanese.ShiftJIS.NewEncoder().String("name=試験音源\nimage=portrait.bmp\n")
	readme, _ := japanese.ShiftJIS.NewEncoder().String("これは説明です。\n")
	writeBankFiles(t, root, map[string]string{"oto.ini": testOtoLine, "portrait.bmp": "BM", "character.txt": character, "README.TXT": readme})
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Name != "試験音源" || summary.ImagePath != filepath.Join(root, "portrait.bmp") || summary.ReadmePath == "" {
		t.Fatalf("summary = %#v", summary)
	}
	presentation, err := LoadPresentation(summary)
	if err != nil || !strings.Contains(presentation.ReadmeText, "説明") || !strings.Contains(presentation.CharacterText, "image=") {
		t.Fatalf("presentation = %#v, %v", presentation, err)
	}
}

func TestInspectImages(t *testing.T) {
	for _, test := range []struct {
		name                string
		files               map[string]string
		wantImage, portrait string
	}{
		{"character.yaml image when character.txt has none", map[string]string{
			"character.txt":  "name=テスト音源\n",
			"character.yaml": "name: テスト音源 Ver1.5\nimage: icon.bmp\nportrait: portrait.webp\n",
			"icon.bmp":       "BM",
		}, "icon.bmp", ""},
		{"character.txt image wins", map[string]string{
			"character.txt": "image=\"card bmp\"\n", "character.yaml": "image: yaml.png\n",
			"card bmp": "BM", "yaml.png": "PNG",
		}, "card bmp", ""},
		{"root image without metadata", map[string]string{"icon.bmp": "BM", "wallpaper.png": "PNG"}, "icon.bmp", ""},
		{"character.yaml portrait", map[string]string{
			"character.txt": "image=icon.bmp\n", "character.yaml": "portrait: \"tachie image.png\"\n",
			"icon.bmp": "BM", "tachie image.png": "PNG",
		}, "icon.bmp", "tachie image.png"},
		{"paths outside voicebank", map[string]string{
			"character.txt": "image=../outside.bmp\n", "character.yaml": "portrait: ../outside.png\n",
			"../outside.bmp": "BM", "../outside.png": "PNG",
		}, "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "bank")
			test.files["oto.ini"] = testOtoLine
			writeBankFiles(t, root, test.files)
			summary, err := Inspect(root)
			if err != nil {
				t.Fatal(err)
			}
			want := func(name string) string {
				if name == "" {
					return ""
				}
				return filepath.Join(root, name)
			}
			if summary.ImagePath != want(test.wantImage) || summary.PortraitPath != want(test.portrait) {
				t.Fatalf("image=%q portrait=%q", summary.ImagePath, summary.PortraitPath)
			}
		})
	}
}

func TestInspectFindsNestedOtoWithoutParsingIt(t *testing.T) {
	root := t.TempDir()
	writeBankFiles(t, root, map[string]string{"append/oto.ini": "this is not a valid oto line\n"})
	got, err := Inspect(root)
	if err != nil || got.Path != root {
		t.Fatalf("Inspect() = %#v, %v", got, err)
	}
}
