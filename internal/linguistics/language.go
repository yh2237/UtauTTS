package linguistics

import "strings"

const (
	LanguageJapanese   = "ja"
	LanguageEnglish    = "en"
	LanguageChinese    = "zh"
	LanguageSpanish    = "es"
	LanguagePortuguese = "pt"

	PhonemizerJapanese       = "ja-kana"
	PhonemizerEnglish        = "en-arpasing"
	PhonemizerEnglishDelta   = "en-delta"
	PhonemizerEnglishVCCV    = "en-vccv"
	PhonemizerEnglishCV      = "en-cv"
	PhonemizerEnglishKana    = "en-ja"
	PhonemizerChinese        = "zh-cvvc"
	PhonemizerChineseKana    = "zh-ja"
	PhonemizerSpanish        = "es-syllable"
	PhonemizerSpanishKana    = "es-ja"
	PhonemizerPortuguese     = "pt-syllable"
	PhonemizerPortugueseKana = "pt-ja"
)

func KanaApproximation(phonemizer string) bool {
	switch phonemizer {
	case PhonemizerEnglishKana, PhonemizerChineseKana, PhonemizerSpanishKana, PhonemizerPortugueseKana:
		return true
	}
	return false
}

// NormalizeLanguageは言語コードをja/en/zh/es/ptへ揃える。空は日本語。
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
