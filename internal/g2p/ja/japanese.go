package ja

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type dictionarySegment struct {
	matched bool
	text    string
	reading string
}

// splitDictionaryは最長一致で本文を辞書部分と通常部分へ分割する。
func splitDictionary(text string, replacements []replacement) []dictionarySegment {
	var result []dictionarySegment
	ordinaryStart := 0
	flush := func(end int) {
		if end > ordinaryStart {
			result = append(result, dictionarySegment{text: text[ordinaryStart:end]})
		}
	}
	for index := 0; index < len(text); {
		matched := false
		for _, item := range replacements {
			if !strings.HasPrefix(text[index:], item.surface) {
				continue
			}
			flush(index)
			result = append(result, dictionarySegment{matched: true, reading: item.reading})
			index += len(item.surface)
			ordinaryStart = index
			matched = true
			break
		}
		if matched {
			continue
		}
		_, size := utf8.DecodeRuneInString(text[index:])
		if size == 0 {
			size = 1
		}
		index += size
	}
	flush(len(text))
	return result
}

type replacement struct {
	surface string
	reading string
}

func dictionaryReplacements(dictionary map[string]string) []replacement {
	replacements := make([]replacement, 0, len(dictionary))
	for surface, reading := range dictionary {
		if strings.TrimSpace(surface) == "" || strings.TrimSpace(reading) == "" {
			continue
		}
		replacements = append(replacements, replacement{surface: surface, reading: reading})
	}
	if len(replacements) == 0 {
		return nil
	}
	sort.Slice(replacements, func(i, j int) bool {
		if len(replacements[i].surface) != len(replacements[j].surface) {
			return len(replacements[i].surface) > len(replacements[j].surface)
		}
		return replacements[i].surface < replacements[j].surface
	})
	return replacements
}

// ApplyDictionaryは最長一致で辞書置換を行う。
func ApplyDictionary(text string, dictionary map[string]string) string {
	if text == "" || len(dictionary) == 0 {
		return text
	}
	replacements := dictionaryReplacements(dictionary)
	if len(replacements) == 0 {
		return text
	}

	var result strings.Builder
	result.Grow(len(text))
	for _, segment := range splitDictionary(text, replacements) {
		if segment.matched {
			result.WriteString(segment.reading)
		} else {
			result.WriteString(segment.text)
		}
	}
	return result.String()
}

// ApplyDictionaryForAnalysisは、辞書の読みを助詞として再解釈されにくいカタカナで本文へ埋め込む。
func ApplyDictionaryForAnalysis(text string, dictionary map[string]string) string {
	replacements := dictionaryReplacements(dictionary)
	if len(replacements) == 0 {
		return correctReadings(text)
	}
	var result strings.Builder
	for _, segment := range splitDictionary(text, replacements) {
		if segment.matched {
			result.WriteString(normalizeDictionaryReading(segment.reading))
		} else {
			result.WriteString(correctReadings(segment.text))
		}
	}
	return result.String()
}

var yellowNoun = regexp.MustCompile(`(^|[^\p{Han}])黄色([はがをにのとでやも、。！？]|$)`)
var readingCorrections = strings.NewReplacer("延々", "エンエン", "よく解る", "よくワカル", "髙", "高", "﨑", "崎", "𠮷", "吉", "°C", "℃")

// 「幾何の」のような漢字語の一部は対象外にする。
var nanPronounReadings = []struct {
	surface string
	reading string
}{
	{"です", "ナンです"},
	{"でし", "ナンでし"},
	{"でご", "ナンでご"},
	{"であ", "ナンであ"},
	{"でも", "ナンでも"},
	{"だ", "ナンだ"},
	{"て", "ナンて"},
	{"じゃ", "ナンじゃ"},
	{"とか", "ナンとか"},
	{"の", "ナンの"},
	{"せ", "ナンセ"},
	{"な", "ナンな"},
}

func correctReadings(text string) string {
	for range 2 {
		text = yellowNoun.ReplaceAllString(text, "${1}キイロ${2}")
	}
	text = correctNanPronouns(text)
	return readingCorrections.Replace(text)
}

func correctNanPronouns(text string) string {
	if !strings.Contains(text, "何") {
		return text
	}
	runes := []rune(text)
	var result strings.Builder
	result.Grow(len(text) + 8)
	for index := 0; index < len(runes); {
		if runes[index] == '何' && (index == 0 || !unicode.Is(unicode.Han, runes[index-1])) {
			matched := false
			for _, candidate := range nanPronounReadings {
				suffix := []rune(candidate.surface)
				if index+1+len(suffix) > len(runes) || string(runes[index+1:index+1+len(suffix)]) != candidate.surface {
					continue
				}
				result.WriteString(candidate.reading)
				index += 1 + len(suffix)
				matched = true
				break
			}
			if matched {
				continue
			}
		}
		result.WriteRune(runes[index])
		index++
	}
	return result.String()
}

func normalizeDictionaryReading(reading string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ぁ' && r <= 'ゖ' {
			return r + 0x60
		}
		return r
	}, strings.TrimSpace(reading))
}
