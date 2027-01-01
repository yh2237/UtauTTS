package modelstore

import "github.com/yh2237/UtauTTS/internal/linguistics"

const (
	KindProsody  = "prosody"
	KindAcoustic = "acoustic"
)

type Role struct {
	Kind         string
	Language     string
	DefaultID    string
	PhoneProsody bool
}

var Roles = []Role{
	{Kind: KindProsody, Language: linguistics.LanguageJapanese, DefaultID: "frame-intonation-tcn-v12"},
	{Kind: KindProsody, Language: linguistics.LanguageEnglish, PhoneProsody: true, DefaultID: "english-prosody-v6"},
	{Kind: KindProsody, Language: linguistics.LanguageChinese, PhoneProsody: true, DefaultID: "chinese-prosody-v1"},
	{Kind: KindProsody, Language: linguistics.LanguageSpanish, PhoneProsody: true, DefaultID: "spanish-prosody-v1"},
	{Kind: KindProsody, Language: linguistics.LanguagePortuguese, PhoneProsody: true, DefaultID: "portuguese-prosody-v1"},
	{Kind: KindProsody, Language: linguistics.LanguageKorean, PhoneProsody: true, DefaultID: "korean-prosody-v1"},
	{Kind: KindAcoustic, Language: linguistics.LanguageEnglish, DefaultID: "english-acoustic-v1"},
	{Kind: KindAcoustic, Language: linguistics.LanguageChinese, DefaultID: "chinese-acoustic-v1"},
	{Kind: KindAcoustic, Language: linguistics.LanguageSpanish, DefaultID: "spanish-acoustic-v1"},
	{Kind: KindAcoustic, Language: linguistics.LanguagePortuguese, DefaultID: "portuguese-acoustic-v1"},
	{Kind: KindAcoustic, Language: linguistics.LanguageKorean, DefaultID: "korean-acoustic-v1"},
}

func ValidKind(kind string) bool {
	return kind == KindProsody || kind == KindAcoustic
}

func FindRole(kind, language string) Role {
	language = linguistics.NormalizeLanguage(language)
	for _, role := range Roles {
		if role.Kind == kind && role.Language == language {
			return role
		}
	}
	return Role{}
}

func DefaultID(kind, language string) string { return FindRole(kind, language).DefaultID }

func Languages(kind string) []string {
	var languages []string
	for _, role := range Roles {
		if role.Kind == kind {
			languages = append(languages, role.Language)
		}
	}
	return languages
}
