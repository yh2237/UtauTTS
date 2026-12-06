package voicebank

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

func TestDiscoverVoicebanksUsesMetadataNameAndSorts(t *testing.T) {
	root := t.TempDir()
	makeBank := func(directory, name string) {
		dir := filepath.Join(root, directory)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "character.txt"), []byte("name="+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	makeBank("second", "乙")
	makeBank("first", "甲")
	if err := os.Mkdir(filepath.Join(root, "not-a-bank"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "乙" || got[1].Name != "甲" {
		t.Fatalf("voicebanks = %#v", got)
	}
}

func TestInspectFindsSafeImageAndPresentationText(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "portrait.bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	character, _ := japanese.ShiftJIS.NewEncoder().Bytes([]byte("name=試験音源\nimage=portrait.bmp\n"))
	readme, _ := japanese.ShiftJIS.NewEncoder().Bytes([]byte("これは説明です。\n"))
	if err := os.WriteFile(filepath.Join(root, "character.txt"), character, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.TXT"), readme, 0o644); err != nil {
		t.Fatal(err)
	}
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

func TestInspectRejectsImageOutsideVoicebank(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "bank")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside.bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.txt"), []byte("image=../outside.bmp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ImagePath != "" {
		t.Fatalf("unsafe image path accepted: %q", summary.ImagePath)
	}
}

func TestInspectUsesCharacterYAMLImageWhenCharacterTextHasNone(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.txt"), []byte("name=テスト音源\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	yaml := "name: テスト音源 Ver1.5\n" +
		"localized_names:\nen-US: Test Voice\n" +
		"image: icon.bmp\n" +
		"portrait: portrait.webp\n" +
		"portrait_opacity: 0.67\n"
	if err := os.WriteFile(filepath.Join(root, "character.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "icon.bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Name != "テスト音源" {
		t.Fatalf("name = %q", summary.Name)
	}
	if want := filepath.Join(root, "icon.bmp"); summary.ImagePath != want {
		t.Fatalf("image = %q, want %q", summary.ImagePath, want)
	}
}

func TestInspectFindsRootImagesWithoutMetadata(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "icon.bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "wallpaper.png"), []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "icon.bmp"); summary.ImagePath != want {
		t.Fatalf("image = %q, want %q", summary.ImagePath, want)
	}
}

func TestInspectCharacterTextImageWinsOverCharacterYAML(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.txt"), []byte("image=\"card bmp\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.yaml"), []byte("image: yaml.png\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "card bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "yaml.png"), []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "card bmp"); summary.ImagePath != want {
		t.Fatalf("image = %q, want %q", summary.ImagePath, want)
	}
}

func TestDiscoverAcceptsVoicebankRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Discover(root)
	if err != nil || len(got) != 1 || got[0].Path != root {
		t.Fatalf("Discover() = %#v, %v", got, err)
	}
}

func TestDiscoverFindsOneLevelWrappedVoicebank(t *testing.T) {
	root := t.TempDir()
	inner := filepath.Join(root, "bundle", "bundle")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "character.txt"), []byte("name=二重ルート音源\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != inner || got[0].Name != "二重ルート音源" {
		t.Fatalf("Discover() = %#v", got)
	}
}

func TestDiscoverFindsMetadataRootInsideTwoWrappers(t *testing.T) {
	root := t.TempDir()
	bankRoot := filepath.Join(root, "archive", "voice-library")
	otoRoot := filepath.Join(bankRoot, "english")
	if err := os.MkdirAll(otoRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bankRoot, "character.txt"), []byte("name=Test English\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otoRoot, "oto.ini"), []byte("a.wav=- h@,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Discover(root)
	if err != nil || len(got) != 1 || got[0].Path != bankRoot || got[0].Name != "Test English" {
		t.Fatalf("Discover() = %#v, %v", got, err)
	}
}

func TestInspectFindsNestedOtoWithoutParsingIt(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "append")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "oto.ini"), []byte("this is not a valid oto line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Inspect(root)
	if err != nil || got.Path != root {
		t.Fatalf("Inspect() = %#v, %v", got, err)
	}
}

func TestInspectUsesCharacterYAMLPortrait(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.txt"), []byte("name=立ち絵音源\nimage=icon.bmp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	yaml := "portrait: \"tachie image.png\"\n" +
		"portrait_opacity: 0.67\n" +
		"portrait_height: 640\n"
	if err := os.WriteFile(filepath.Join(root, "character.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "icon.bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tachie image.png"), []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "tachie image.png"); summary.PortraitPath != want {
		t.Fatalf("portrait = %q, want %q", summary.PortraitPath, want)
	}
	if want := filepath.Join(root, "icon.bmp"); summary.ImagePath != want {
		t.Fatalf("image = %q, want %q", summary.ImagePath, want)
	}
	if summary.PortraitHeight != 640 {
		t.Fatalf("portrait height = %d", summary.PortraitHeight)
	}
}

func TestInspectPortraitStaysEmptyWithoutCharacterYAML(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.txt"), []byte("image=icon.bmp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "icon.bmp"), []byte("BM"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "icon.bmp"); summary.ImagePath != want {
		t.Fatalf("image = %q, want %q", summary.ImagePath, want)
	}
	// 立ち絵はcharacter.yamlの指定だけを使う。アイコン画像で代用しない。
	if summary.PortraitPath != "" {
		t.Fatalf("portrait = %q, want empty", summary.PortraitPath)
	}
	if summary.PortraitHeight != 0 {
		t.Fatalf("portrait height = %d", summary.PortraitHeight)
	}
}

func TestInspectRejectsPortraitOutsideVoicebank(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "bank")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "oto.ini"), []byte("a.wav=あ,0,0,0,0,0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside.png"), []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "character.yaml"), []byte("portrait: ../outside.png\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if summary.PortraitPath != "" {
		t.Fatalf("unsafe portrait path accepted: %q", summary.PortraitPath)
	}
}
