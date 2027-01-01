package linguistics

import (
	"slices"
	"strings"
)

const (
	LanguageJapanese   = "ja"
	LanguageEnglish    = "en"
	LanguageChinese    = "zh"
	LanguageSpanish    = "es"
	LanguagePortuguese = "pt"
	LanguageKorean     = "ko"

	PhonemizerJapanese     = "ja-kana"
	PhonemizerEnglish      = "en-arpasing"
	PhonemizerEnglishDelta = "en-delta"
	PhonemizerEnglishVCCV  = "en-vccv"
	PhonemizerEnglishCV    = "en-cv"
	PhonemizerChinese      = "zh-cvvc"
	PhonemizerSpanish      = "es-syllable"
	PhonemizerPortuguese   = "pt-syllable"
	PhonemizerKorean       = "ko-syllable"

	PhonemizerJapaneseApproximate   = "ja-approx"
	PhonemizerEnglishApproximate    = "en-approx"
	PhonemizerChineseApproximate    = "zh-approx"
	PhonemizerSpanishApproximate    = "es-approx"
	PhonemizerPortugueseApproximate = "pt-approx"
	PhonemizerKoreanApproximate     = "ko-approx"
)

type Language struct {
	Code        string
	Phonemizers []string
	Approximate string
	Consonants  map[string]string
}

var Languages = []Language{
	{
		Code: LanguageJapanese, Phonemizers: []string{PhonemizerJapanese}, Approximate: PhonemizerJapaneseApproximate,
		Consonants: map[string]string{
			"ky": "kʲ", "g": "ɡ", "gy": "ɡʲ", "sh": "ɕ", "j": "dʑ", "ch": "tɕ", "ny": "ɲ", "hy": "ç", "f": "ɸ",
			"by": "bʲ", "py": "pʲ", "my": "mʲ", "y": "j", "r": "ɾ", "ry": "ɾʲ",
		},
	},
	{
		Code:        LanguageEnglish,
		Phonemizers: []string{PhonemizerEnglish, PhonemizerEnglishDelta, PhonemizerEnglishVCCV, PhonemizerEnglishCV},
		Approximate: PhonemizerEnglishApproximate,
		Consonants: map[string]string{
			"ch": "tʃ", "dh": "ð", "dx": "ɾ", "g": "ɡ", "hh": "h", "jh": "dʒ", "ng": "ŋ", "q": "ʔ",
			"r": "ɹ", "sh": "ʃ", "th": "θ", "y": "j", "zh": "ʒ",
		},
	},
	{
		Code: LanguageChinese, Phonemizers: []string{PhonemizerChinese}, Approximate: PhonemizerChineseApproximate,
		Consonants: map[string]string{
			"b": "p", "p": "pʰ", "d": "t", "t": "tʰ", "g": "k", "k": "kʰ", "h": "x", "j": "tɕ", "q": "tɕʰ", "x": "ɕ",
			"zh": "tʂ", "ch": "tʂʰ", "sh": "ʂ", "r": "ɻ", "z": "ts", "c": "tsʰ", "y": "j", "ng": "ŋ", "v": "y",
		},
	},
	{
		Code: LanguageSpanish, Phonemizers: []string{PhonemizerSpanish}, Approximate: PhonemizerSpanishApproximate,
		Consonants: map[string]string{"ʧ": "tʃ", "β": "β̞", "ð": "ð̞", "ɣ": "ɣ̞", "ʝ": "ʝ̞"},
	},
	{
		Code: LanguagePortuguese, Phonemizers: []string{PhonemizerPortuguese}, Approximate: PhonemizerPortugueseApproximate,
		Consonants: map[string]string{"ʧ": "tʃ", "ʤ": "dʒ"},
	},
	{
		Code: LanguageKorean, Phonemizers: []string{PhonemizerKorean}, Approximate: PhonemizerKoreanApproximate,
	},
}

func FindLanguage(code string) Language {
	code = NormalizeLanguage(code)
	for _, language := range Languages {
		if language.Code == code {
			return language
		}
	}
	return Language{}
}

func SupportsLanguage(code string) bool { return FindLanguage(code).Code != "" }

func LanguageChoices() string {
	codes := make([]string, len(Languages))
	for i, language := range Languages {
		codes[i] = language.Code
	}
	last := len(codes) - 1
	return strings.Join(codes[:last], ", ") + ", or " + codes[last]
}

func (language Language) AllPhonemizers() []string {
	result := slices.Clone(language.Phonemizers)
	if language.Approximate != "" {
		result = append(result, language.Approximate)
	}
	return result
}

func Approximate(phonemizer string) bool {
	return phonemizer != "" && slices.ContainsFunc(Languages, func(language Language) bool { return language.Approximate == phonemizer })
}

func ConsonantSound(language, symbol string) string {
	symbol = strings.ToLower(strings.TrimSpace(symbol))
	if sound, ok := FindLanguage(language).Consonants[symbol]; ok {
		return sound
	}
	return symbol
}

func NormalizeLanguage(language string) string {
	value := strings.ToLower(strings.TrimSpace(language))
	if value == "" {
		return LanguageJapanese
	}
	if index := strings.IndexAny(value, "-_"); index > 0 {
		value = value[:index]
	}
	if value == "cmn" {
		return LanguageChinese
	}
	return value
}

// JapanesePlanは言語または発音形式が日本語かを返す。
func JapanesePlan(language, phonemizer string) bool {
	if NormalizeLanguage(language) == LanguageJapanese {
		return true
	}
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(phonemizer)), LanguageJapanese)
}
