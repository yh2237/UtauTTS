package voicebank

import (
	"strings"
	"unicode"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func (b *Bank) SuggestedLanguage() (language, phonemizer string) {
	b.suggestedOnce.Do(func() {
		b.suggestedLanguage, b.suggestedFormat = b.suggestLanguage()
	})
	return b.suggestedLanguage, b.suggestedFormat
}

func (b *Bank) suggestLanguage() (string, string) {
	configured := strings.ToLower(b.DefaultPhonemizer)
	if strings.Contains(configured, "chinese") {
		return linguistics.LanguageChinese, linguistics.PhonemizerChinese
	}
	if strings.Contains(configured, "spanish") {
		return linguistics.LanguageSpanish, linguistics.PhonemizerSpanish
	}
	if strings.Contains(configured, "portuguese") {
		return linguistics.LanguagePortuguese, linguistics.PhonemizerPortuguese
	}
	if strings.Contains(configured, "korean") {
		return linguistics.LanguageKorean, linguistics.PhonemizerKorean
	}
	if strings.Contains(configured, "englishvccv") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishVCCV
	}
	if strings.Contains(configured, "cpv") || strings.Contains(configured, "c+v") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishCV
	}
	if strings.Contains(configured, "arpasing") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglish
	}
	if strings.Contains(configured, "xsampa") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishDelta
	}
	// 音高ごとの収録は、別名に接頭辞・接尾辞が付く。
	affixes := []Affix{{}}
	for _, subbank := range b.Subbanks {
		affixes = append(affixes, Affix{Prefix: subbank.Prefix, Suffix: subbank.Suffix})
	}
	for _, affix := range b.PrefixMap {
		affixes = append(affixes, affix)
	}
	// prefix.mapのない音源は、別名の末尾に音高（B3、A#3など）を付ける。
	bases := map[string]bool{}
	for alias := range b.Entries {
		bases[alias] = true
		if base, _, ok := splitToneSuffix(alias); ok {
			bases[base] = true
		}
	}
	has := func(aliases ...string) bool {
		for _, alias := range aliases {
			for _, affix := range affixes {
				key := affix.Prefix + alias + affix.Suffix
				if len(b.Entries[key]) > 0 || bases[key] {
					return true
				}
			}
		}
		return false
	}
	// OpenUtauの英語の発音変換は、音源の直下にある自分の設定ファイルを読む。
	for _, config := range []struct{ file, phonemizer string }{
		{"envccv.yaml", linguistics.PhonemizerEnglishVCCV}, {"en-xsampa.yaml", linguistics.PhonemizerEnglishDelta}, {"en-cPv.yaml", linguistics.PhonemizerEnglishCV},
	} {
		if b.Root == "" || findRootFile(b.Root, config.file, b.rootEntries...) == "" {
			continue
		}
		// C+VとARPAsingの両方の設定を同梱した音源は、二音素があればARPAsingで使う。
		if config.phonemizer == linguistics.PhonemizerEnglishCV && has("hh ah", "ah l") {
			continue
		}
		return linguistics.LanguageEnglish, config.phonemizer
	}
	if has("geo", "- geo", "-geo") && has("geu", "- geu", "-geu") {
		return linguistics.LanguageKorean, linguistics.PhonemizerKorean
	}
	if has("-h@", "-hA", "-b&") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishVCCV
	}
	if has("- hV", "- h@", "V l", "@ l") && has("h{", "- h{") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishDelta
	}
	// C+VはARPAbetの子音・母音を単音で録音し、-C/-V, C/V, C-/V- を持つ。
	// 子音文脈のCV/VCを含むARPAsingとは「V -」終端と単音母音の有無で区別する。
	if has("- aa", "- ah", "- ao") && has("aa -", "ah -", "ao -") && !has("hh ah", "ah l") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishCV
	}
	// ARPAsingは「- hh」「hh ah」のような子音文脈の別名を持つ。単音だけのC+Vより先に見る。
	if has("- hh", "hh ah", "ah l") || len(b.ARPAsing) > 0 {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglish
	}
	// OpenUtauのC+V（en-cPv.yaml）は、ARPAbetの子音と母音を区切りなしの単音で録音する。
	if has("aa", "ah", "ao", "eh", "ih", "iy") && has("hh", "jh", "dh", "ng") {
		return linguistics.LanguageEnglish, linguistics.PhonemizerEnglishCV
	}
	if has("- ni", "ni") && has("hao", "- hao") {
		return linguistics.LanguageChinese, linguistics.PhonemizerChinese
	}
	if has("rra", "rre", "- rra", "- rre") && has("lla", "lle", "ña", "nna", "- lla", "- ña") {
		return linguistics.LanguageSpanish, linguistics.PhonemizerSpanish
	}
	if has("6~", "- 6~", "an p", "- an") && has("tSi", "dZi", "lh a", "nh a") {
		return linguistics.LanguagePortuguese, linguistics.PhonemizerPortuguese
	}
	for alias := range b.Entries {
		if containsKana(alias) {
			return linguistics.LanguageJapanese, linguistics.PhonemizerJapanese
		}
	}
	return linguistics.LanguageJapanese, linguistics.PhonemizerJapaneseApproximate
}

func (b *Bank) PhonemizerFor(language string) (string, string) {
	suggested, format := b.SuggestedLanguage()
	if strings.TrimSpace(language) == "" {
		return suggested, format
	}
	definition := linguistics.FindLanguage(language)
	if definition.Code == suggested {
		return suggested, format
	}
	if definition.Code == linguistics.LanguageJapanese && b.RecordsKana() {
		return definition.Code, linguistics.PhonemizerJapanese
	}
	return linguistics.NormalizeLanguage(language), definition.Approximate
}

func (b *Bank) RecordsKana() bool {
	missing := map[string]bool{"あ": true, "い": true, "う": true, "え": true, "お": true}
	for alias := range b.Entries {
		delete(missing, strings.Map(func(r rune) rune {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana) {
				return r
			}
			return -1
		}, alias))
		if len(missing) == 0 {
			return true
		}
	}
	return false
}

// splitToneSuffixは別名の末尾の音高（B3、A#3など）を分ける。
func splitToneSuffix(alias string) (string, string, bool) {
	trimmed := strings.TrimSpace(alias)
	if trimmed == "" {
		return alias, "", false
	}
	if index := strings.LastIndexAny(trimmed, " \t"); index >= 0 {
		if token := trimmed[index+1:]; token != "" {
			if _, ok := toneNumber(token); ok {
				if base := strings.TrimSpace(trimmed[:index]); base != "" {
					return base, token, true
				}
			}
		}
	}
	for size := 3; size >= 2; size-- {
		if len(trimmed) <= size {
			continue
		}
		suffix := trimmed[len(trimmed)-size:]
		if _, ok := toneNumber(suffix); !ok {
			continue
		}
		base := trimmed[:len(trimmed)-size]
		if len(base) > 1 && (base[len(base)-1] == '_' || base[len(base)-1] == '-') {
			base = base[:len(base)-1]
		}
		return base, suffix, true
	}
	return alias, "", false
}
