package voicebank

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/utauio/prefixmap"

	"github.com/yh2237/UtauTTS/internal/midi"
	"github.com/yh2237/UtauTTS/internal/oto"
)

type Affix struct {
	Prefix string
	Suffix string
}

type characterTextData struct {
	Name  string
	Image string
}

func (b *Bank) loadMetadata(rootEntries ...[]os.DirEntry) {
	if len(rootEntries) == 0 {
		entries, _ := os.ReadDir(b.Root)
		rootEntries = [][]os.DirEntry{entries}
	}
	if path := findRootFile(b.Root, "character.txt", rootEntries...); path != "" {
		if text, err := readMetadata(path); err == nil {
			if name := parseCharacterText(text).Name; name != "" {
				b.Name = name
			}
		}
	}
	config, path, yamlDiagnostics := readCharacterYAML(b.Root, rootEntries...)
	if path != "" {
		b.CharacterYAML = path
		b.Subbanks = config.Subbanks
		b.Diagnostics = append(b.Diagnostics, yamlDiagnostics...)
		b.DefaultPhonemizer = config.DefaultPhonemizer
		b.useFilenameAsAlias = config.UseFilenameAsAlias
		if config.Name != "" {
			b.Name = config.Name
		}
	}
	path = findRootFile(b.Root, "prefix.map", rootEntries...)
	if path == "" {
		return
	}
	text, err := readMetadata(path)
	if err != nil {
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: path, Message: err.Error()})
		return
	}
	diagnostics, err := prefixmap.Scan(text, func(entry prefixmap.Entry) {
		b.PrefixMap[entry.Tone] = Affix{Prefix: entry.Prefix, Suffix: entry.Suffix}
	})
	if err != nil {
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: path, Message: err.Error()})
	}
	for _, diagnostic := range diagnostics {
		b.Diagnostics = append(b.Diagnostics, Diagnostic{Path: path, Line: diagnostic.Line, Message: diagnostic.Message})
	}
}

func parseCharacterText(text string) characterTextData {
	var result characterTextData
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			key, value, ok = strings.Cut(line, ":")
		}
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), unquoteMetadataValue(strings.TrimSpace(value))
		switch {
		case strings.EqualFold(key, "name"):
			if value != "" {
				result.Name = value
			}
		case key == "名前":
			if result.Name == "" && value != "" {
				result.Name = value
			}
		case strings.EqualFold(key, "image"):
			if result.Image == "" && value != "" {
				result.Image = value
			}
		}
	}
	return result
}

func unquoteMetadataValue(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

func readMetadata(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text, _, err := oto.Decode(data)
	return text, err
}

// 一覧の共有は読込呼出し内だけ。次回読込では新しい一覧を取得する。
func findRootFile(root, name string, snapshot ...[]os.DirEntry) string {
	var entries []os.DirEntry
	if len(snapshot) > 0 {
		entries = snapshot[0]
	} else {
		var err error
		entries, err = os.ReadDir(root)
		if err != nil {
			return ""
		}
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(entry.Name(), name) {
			return filepath.Join(root, entry.Name())
		}
	}
	return ""
}

const DefaultTone = midi.DefaultTone

func (b *Bank) AffixForTone(tone string) (Affix, bool) {
	affix, _, ok := b.AffixForToneAndColor(tone, "")
	return affix, ok
}

func (b *Bank) AffixForToneAndColor(tone, color string) (Affix, Subbank, bool) {
	tone = strings.ToUpper(strings.TrimSpace(tone))
	if tone == "" {
		tone = DefaultTone
	}
	if len(b.Subbanks) > 0 {
		if subbank, ok := selectSubbank(b.Subbanks, tone, color); ok {
			if subbank.Tone == "" {
				subbank.Tone = tone
			}
			return Affix{Prefix: subbank.Prefix, Suffix: subbank.Suffix}, subbank, true
		}
		if strings.TrimSpace(color) != "" {
			return Affix{}, Subbank{}, false
		}
	}
	if len(b.PrefixMap) == 0 {
		return Affix{}, Subbank{}, false
	}
	if affix, ok := b.PrefixMap[tone]; ok {
		return affix, Subbank{ID: "prefix.map", Prefix: affix.Prefix, Suffix: affix.Suffix, Tone: tone}, true
	}
	target, ok := toneNumber(tone)
	if !ok {
		return Affix{}, Subbank{}, false
	}
	bestDistance := int(^uint(0) >> 1)
	bestTone := ""
	var best Affix
	found := false
	for candidate, affix := range b.PrefixMap {
		number, valid := toneNumber(candidate)
		if !valid {
			continue
		}
		distance := number - target
		if distance < 0 {
			distance = -distance
		}
		if distance < bestDistance || (distance == bestDistance && (bestTone == "" || candidate < bestTone)) {
			bestDistance = distance
			bestTone = candidate
			best = affix
			found = true
		}
	}
	return best, Subbank{ID: "prefix.map", Prefix: best.Prefix, Suffix: best.Suffix, Tone: bestTone}, found
}

func selectSubbank(subbanks []Subbank, tone, color string) (Subbank, bool) {
	color = strings.TrimSpace(color)
	var best Subbank
	found := false
	bestDistance := int(^uint(0) >> 1)
	target, targetOK := toneNumber(tone)
	for _, candidate := range subbanks {
		if strings.TrimSpace(candidate.Color) != color {
			continue
		}
		distance := 0
		if targetOK {
			distance = subbankToneDistance(candidate, target)
		}
		if !found || distance < bestDistance || (distance == bestDistance && candidate.Order < best.Order) {
			best, bestDistance, found = candidate, distance, true
			if targetOK {
				best.Tone = toneAtSubbankDistance(candidate, target)
			}
		}
	}
	return best, found
}

func toneAtSubbankDistance(subbank Subbank, target int) string {
	if len(subbank.ToneRanges) == 0 {
		return midi.Name(target)
	}
	best := target
	bestDistance := int(^uint(0) >> 1)
	for _, toneRange := range subbank.ToneRanges {
		value := target
		if value < toneRange.Low {
			value = toneRange.Low
		} else if value > toneRange.High {
			value = toneRange.High
		}
		distance := value - target
		if distance < 0 {
			distance = -distance
		}
		if distance < bestDistance {
			best, bestDistance = value, distance
		}
	}
	return midi.Name(best)
}

func subbankToneDistance(subbank Subbank, target int) int {
	if len(subbank.ToneRanges) == 0 {
		return 0
	}
	best := int(^uint(0) >> 1)
	for _, toneRange := range subbank.ToneRanges {
		distance := 0
		if target < toneRange.Low {
			distance = toneRange.Low - target
		} else if target > toneRange.High {
			distance = target - toneRange.High
		}
		if distance < best {
			best = distance
		}
	}
	return best
}

// ToneFrequencyは音名（例: C4）の周波数を返す。空や解釈できない値はfalse。
func ToneFrequency(tone string) (float64, bool) {
	number, ok := toneNumber(tone)
	if !ok {
		return 0, false
	}
	return midi.Frequency(number), true
}

func toneNumber(tone string) (int, bool) {
	n, err := midi.ParseName(tone)
	return n, err == nil
}
