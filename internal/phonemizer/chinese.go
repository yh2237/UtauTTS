package phonemizer

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type chineseCVVCPhonemizer struct{}

func (chineseCVVCPhonemizer) ID() string       { return linguistics.PhonemizerChinese }
func (chineseCVVCPhonemizer) Language() string { return linguistics.LanguageChinese }

func (chineseCVVCPhonemizer) Aliases(utterance linguistics.Utterance, presamp voicebank.PresampConfig) ([]voicebank.AliasHints, error) {
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	previous := ""
	for i, mora := range morae {
		if mora.Pause {
			previous = ""
			continue
		}
		syllables := chineseSpellings(mora.Text, presamp)
		onset := 0
		if mora.Consonant != "" {
			onset = 1
		}
		last := len(mora.Phones) - onset - 1

		var main, transition spannedAliases
		if previous == "" {
			main.add(-onset, 0, last, prefixed("- ", syllables)...)
		} else if onset == 0 {
			main.add(-1, 0, last, prefixed(previous+" ", syllables)...)
		}
		main.add(-onset, 0, last, syllables...)
		main.add(-onset, 0, last, prefixed("_", syllables)...)
		main.add(-onset, 0, last, prefixed("- ", syllables)...)
		if previous != "" && onset > 0 {
			transition.add(-2, -1, -1, prefixed(previous+" ", chineseInitials(mora, syllables, presamp))...)
		}
		hint := voicebank.AliasHints{
			Main: main.names, MainKinds: repeatAliasKind("cv", len(main.names)), MainSpans: main.spans, MainFirstAvailable: true,
			Transition: transition.names, TransitionSpans: transition.spans, TransitionBeforeNote: len(transition.names) > 0,
		}
		previous = chineseRhyme(mora, syllables, presamp)
		if i+1 == len(morae) || morae[i+1].Pause {
			var release spannedAliases
			for _, format := range presamp.Endings {
				release.add(last, last+1, last, strings.ReplaceAll(format, "%v%", previous))
			}
			release.add(last, last+1, last, previous+" R")
			hint.Endings, hint.EndingSpans = [][]string{release.names}, [][]voicebank.PhoneSpan{release.spans}
		}
		hints[i] = hint
	}
	return hints, nil
}

var chineseAlternatives = map[string][]string{
	"nve": {"nue"}, "nue": {"nve"}, "lve": {"lue"}, "lue": {"lve"},
	"a": {"a2"}, "o": {"o2", "wo"}, "eng": {"eng2", "en"}, "yo": {"you"}, "lo": {"luo"}, "den": {"deng"}, "lia": {"la"},
}

func chineseSpellings(syllable string, presamp voicebank.PresampConfig) []string {
	if replacement := presamp.Replacements[syllable]; replacement != "" {
		syllable = replacement
	}
	return uniqueStrings(append([]string{syllable}, chineseAlternatives[syllable]...))
}

func chineseInitials(mora linguistics.Mora, syllables []string, presamp voicebank.PresampConfig) []string {
	var initials []string
	for _, syllable := range syllables {
		initials = append(initials, presamp.Consonants[syllable])
	}
	glide := ""
	switch {
	case mora.Consonant == "j" || mora.Consonant == "q" || mora.Consonant == "x":
		glide = "y"
		if strings.HasPrefix(mora.Vowel, "u") {
			glide = "w"
		}
	case strings.HasPrefix(mora.Vowel, "i"):
		glide = "y"
	case strings.HasPrefix(mora.Vowel, "u"):
		glide = "w"
	}
	return uniqueStrings(append(initials, mora.Consonant+glide, mora.Consonant))
}

func chineseRhyme(mora linguistics.Mora, syllables []string, presamp voicebank.PresampConfig) string {
	for _, syllable := range syllables {
		if rhyme := presamp.Vowels[syllable]; rhyme != "" {
			return rhyme
		}
	}
	initial, final := mora.Consonant, mora.Vowel
	palatal := initial == "j" || initial == "q" || initial == "x" || initial == "y"
	switch {
	case final == "i" && (initial == "z" || initial == "c" || initial == "s"):
		return "i0"
	case final == "i" && (initial == "zh" || initial == "ch" || initial == "sh" || initial == "r"):
		return "ir"
	case palatal && final == "u":
		return "v"
	case palatal && final == "un":
		return "vn"
	case final == "ian" || palatal && (final == "uan" || initial == "y" && final == "an"):
		return "en0"
	case final == "ie" || final == "ue" || final == "ve" || initial == "y" && final == "e":
		return "e0"
	}
	switch final {
	case "ia", "ua":
		return "a"
	case "uai":
		return "ai"
	case "uan":
		return "an"
	case "iang", "uang":
		return "ang"
	case "iao":
		return "ao"
	case "ui":
		return "ei"
	case "un":
		return "en"
	case "iong":
		return "ong"
	case "iu":
		return "ou"
	case "uo":
		return "o"
	}
	return final
}
