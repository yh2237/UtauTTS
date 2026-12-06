package voicebank

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Summary struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	Kind          string `json:"kind,omitempty"`
	ImagePath     string `json:"image_path,omitempty"`
	// PortraitPathは立ち絵。character.yamlのportraitを優先し、無ければimageへ退避する。
	PortraitPath string `json:"portrait_path,omitempty"`
	// PortraitHeightは立ち絵の表示高さ（px）。0は音源側で指定が無いことを表す。
	PortraitHeight int    `json:"portrait_height,omitempty"`
	CharacterPath  string `json:"character_path,omitempty"`
	ReadmePath     string `json:"readme_path,omitempty"`
}

type Presentation struct {
	Summary       Summary
	CharacterText string
	ReadmeText    string
}

// Discoverはroot直下と二重展開された1階層内側から音源を探す。
func Discover(root string) ([]Summary, error) {
	if root == "" {
		root = "voice"
	}
	if looksLikeVoicebankRoot(root) {
		if summary, err := Inspect(root); err == nil {
			return []Summary{summary}, nil
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var result []Summary
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		summary, inspectErr := inspectDiscoveredRoot(filepath.Join(root, entry.Name()))
		if inspectErr != nil {
			continue
		}
		result = append(result, summary)
	}
	if len(result) == 0 {
		return nil, ErrNoOto
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Name == result[j].Name {
			return result[i].Path < result[j].Path
		}
		return result[i].Name < result[j].Name
	})
	return result, nil
}

func inspectDiscoveredRoot(root string) (Summary, error) {
	if hasDirectOto(root) || hasVoicebankMetadata(root) {
		if summary, err := Inspect(root); err == nil {
			return summary, nil
		}
	}
	resolved, err := findNestedVoicebankRoot(root)
	if err != nil {
		return Summary{}, err
	}
	return Inspect(resolved)
}

func findVoicebankRoot(root string) (string, error) {
	if hasDirectOto(root) || hasVoicebankMetadata(root) {
		if _, err := Inspect(root); err == nil {
			return root, nil
		}
	}
	return findNestedVoicebankRoot(root)
}

func findNestedVoicebankRoot(root string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var found []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if nested, nestedErr := findVoicebankRoot(filepath.Join(root, entry.Name())); nestedErr == nil {
			found = append(found, nested)
		}
	}
	if len(found) == 1 {
		return found[0], nil
	}
	if len(found) > 1 {
		var preferred []string
		for _, candidate := range found {
			if hasDirectOto(candidate) {
				preferred = append(preferred, candidate)
			}
		}
		if len(preferred) == 1 {
			return preferred[0], nil
		}
		// 複数サブバンクは共通の親を音源ルートにする。
		return root, nil
	}
	return "", ErrNoOto
}

func hasDirectFile(root string, names ...string) bool {
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(root, name)); err == nil && !info.IsDir() {
			return true
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		for _, name := range names {
			if strings.EqualFold(entry.Name(), name) {
				return true
			}
		}
	}
	return false
}

func hasVoicebankMetadata(root string) bool {
	return hasDirectFile(root, "character.txt", "character.yaml", "prefix.map")
}

func hasDirectOto(root string) bool {
	return hasDirectFile(root, "oto.ini")
}

// ResolveDirectoryは開発時の作業ディレクトリを優先し、次に実行ファイル基準で解決する。
func ResolveDirectory(configured string) string {
	if configured == "" {
		configured = "voice"
	}
	if filepath.IsAbs(configured) {
		return filepath.Clean(configured)
	}
	if absolute, err := filepath.Abs(configured); err == nil {
		if info, statErr := os.Stat(absolute); statErr == nil && info.IsDir() {
			return absolute
		}
	}
	if executable, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(executable), configured)
	}
	return configured
}

var errOtoFound = errors.New("oto.ini found")

// Inspectはoto.ini全体を解析せず、音源一覧に必要なメタデータだけを読む。
func Inspect(root string) (Summary, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return Summary{}, err
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return Summary{}, err
	}
	if !info.IsDir() {
		if !strings.EqualFold(filepath.Base(absRoot), "oto.ini") {
			return Summary{}, ErrNoOto
		}
		absRoot = filepath.Dir(absRoot)
	}
	rootEntries, err := os.ReadDir(absRoot)
	if err != nil {
		return Summary{}, err
	}
	found := false
	for _, entry := range rootEntries {
		if !entry.IsDir() && strings.EqualFold(entry.Name(), "oto.ini") {
			found = true
			break
		}
	}
	if !found {
		for _, entry := range rootEntries {
			if !entry.IsDir() {
				continue
			}
			err = filepath.WalkDir(filepath.Join(absRoot, entry.Name()), func(_ string, item fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !item.IsDir() && strings.EqualFold(item.Name(), "oto.ini") {
					found = true
					return errOtoFound
				}
				return nil
			})
			if err != nil && !errors.Is(err, errOtoFound) {
				return Summary{}, err
			}
			if found {
				break
			}
		}
	}
	if !found {
		return Summary{}, ErrNoOto
	}
	characterPath := findRootFile(absRoot, "character.txt", rootEntries)
	name, artwork := presentationIdentityWithEntries(absRoot, characterPath, rootEntries)
	readmePath := findRootFile(absRoot, "readme.txt", rootEntries)
	if readmePath == "" {
		readmePath = findRootFile(absRoot, "readme.md", rootEntries)
	}
	return Summary{
		Name: name, Path: absRoot, Kind: "utau",
		ImagePath: artwork.imagePath, PortraitPath: artwork.portraitPath, PortraitHeight: artwork.portraitHeight,
		CharacterPath: characterPath, ReadmePath: readmePath,
	}, nil
}

// presentationArtworkは音源フォルダから拾う表示用画像。立ち絵はcharacter.yamlのportrait、
// 無ければcharacter.txt等のimageを使う（OpenUtauの解決順に合わせる）。
type presentationArtwork struct {
	imagePath      string
	portraitPath   string
	portraitHeight int
}

func presentationIdentity(root, characterPath string) (string, presentationArtwork) {
	entries, _ := os.ReadDir(root)
	return presentationIdentityWithEntries(root, characterPath, entries)
}

func presentationIdentityWithEntries(root, characterPath string, rootEntries []os.DirEntry) (string, presentationArtwork) {
	name := filepath.Base(root)
	artwork := presentationArtwork{}
	if characterPath != "" {
		if text, err := readMetadata(characterPath); err == nil {
			for line := range strings.SplitSeq(text, "\n") {
				key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
				if !ok {
					continue
				}
				key, value = strings.TrimSpace(key), unquoteMetadataValue(strings.TrimSpace(value))
				switch {
				case strings.EqualFold(key, "name") && value != "":
					name = value
				case strings.EqualFold(key, "image") && artwork.imagePath == "":
					artwork.imagePath = safePresentationFile(root, value)
				}
			}
		}
	}
	if artwork.imagePath == "" {
		artwork.imagePath = characterYAMLImage(root, rootEntries)
	}
	if artwork.imagePath == "" {
		artwork.imagePath = findRootImageIn(root, rootEntries)
	}
	artwork.portraitPath, artwork.portraitHeight = characterYAMLPortrait(root, rootEntries)
	return name, artwork
}

func characterYAMLImage(root string, rootEntries []os.DirEntry) string {
	path := findRootFile(root, "character.yaml", rootEntries)
	if path == "" {
		path = findRootFile(root, "character.yml", rootEntries)
	}
	if path == "" {
		return ""
	}
	text, err := readMetadata(path)
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "image:") {
			continue
		}
		if value := unquoteMetadataValue(strings.TrimSpace(strings.TrimPrefix(line, "image:"))); value != "" {
			return safePresentationFile(root, value)
		}
	}
	return ""
}

// characterYAMLPortraitはcharacter.yamlの立ち絵指定を読む。
// portraitは音源フォルダ内の相対パスだけを受け付け、フォルダ外や欠落ファイルは無視する。
func characterYAMLPortrait(root string, rootEntries []os.DirEntry) (string, int) {
	path := findRootFile(root, "character.yaml", rootEntries)
	if path == "" {
		path = findRootFile(root, "character.yml", rootEntries)
	}
	if path == "" {
		return "", 0
	}
	text, err := readMetadata(path)
	if err != nil {
		return "", 0
	}
	portrait := ""
	height := 0
	for line := range strings.SplitSeq(text, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "portrait":
			if portrait != "" {
				continue
			}
			portrait = safePresentationFile(root, unquoteMetadataValue(strings.TrimSpace(value)))
		case "portrait_height":
			// 極端な値はレイアウト破壊になるので採用しない。
			if parsed, convErr := strconv.Atoi(unquoteMetadataValue(strings.TrimSpace(value))); convErr == nil && parsed > 0 && parsed <= 8192 {
				height = parsed
			}
		}
	}
	return portrait, height
}

func unquoteMetadataValue(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func findRootImageIn(root string, entries []os.DirEntry) string {
	fallback := ""
	for _, entry := range entries {
		if entry.IsDir() || !isImageFile(entry.Name()) {
			continue
		}
		candidate := safePresentationFile(root, entry.Name())
		if candidate == "" {
			continue
		}
		if strings.EqualFold(entry.Name(), "icon.bmp") {
			return candidate
		}
		if fallback == "" {
			fallback = candidate
		}
	}
	return fallback
}

func isImageFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".bmp", ".png", ".jpg", ".jpeg":
		return true
	default:
		return false
	}
}

func safePresentationFile(root, relative string) string {
	if relative == "" || filepath.IsAbs(relative) {
		return ""
	}
	root = filepath.Clean(root)
	candidate := filepath.Clean(filepath.Join(root, filepath.FromSlash(relative)))
	rel, err := filepath.Rel(root, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	if info, err := os.Stat(candidate); err != nil || info.IsDir() {
		return ""
	}
	return candidate
}

func LoadPresentation(summary Summary) (Presentation, error) {
	result := Presentation{Summary: summary}
	var firstErr error
	if summary.CharacterPath != "" {
		result.CharacterText, firstErr = readMetadata(summary.CharacterPath)
	}
	if summary.ReadmePath != "" {
		text, err := readMetadata(summary.ReadmePath)
		if err != nil && firstErr == nil {
			firstErr = err
		} else if err == nil {
			result.ReadmeText = text
		}
	}
	return result, firstErr
}

func looksLikeVoicebankRoot(root string) bool {
	return hasDirectFile(root, "oto.ini", "character.txt", "prefix.map", "dsconfig.yaml")
}
