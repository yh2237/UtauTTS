package notation

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

var notations = map[string]*Notation{
	linguistics.PhonemizerJapanese:     kana,
	linguistics.PhonemizerEnglish:      arpabet,
	linguistics.PhonemizerEnglishCV:    arpabet,
	linguistics.PhonemizerEnglishDelta: xsampa,
	linguistics.PhonemizerEnglishVCCV:  vccv,
	linguistics.PhonemizerChinese:      pinyin,
	linguistics.PhonemizerSpanish:      spanish,
	linguistics.PhonemizerPortuguese:   portuguese,
	linguistics.PhonemizerKorean:       korean,
}

const detectionSamples = 512

func Detect(phonemizer string, aliases []string) *Notation {
	if best := notations[phonemizer]; best != nil && best != kana {
		return best
	}
	step := 1 + len(aliases)/detectionSamples
	best, most := kana, 0
	samples := (len(aliases) + step - 1) / step
	for _, candidate := range []*Notation{kana, arpabet, xsampa, vccv, pinyin, spanish, portuguese, italian, cyrillic} {
		count := 0
		for i := 0; i < len(aliases); i += step {
			if len(candidate.Parse(aliases[i])) > 0 {
				count++
			}
		}
		if count > most && (candidate == kana || candidate == cyrillic || 10*count > 9*samples) {
			best, most = candidate, count
		}
	}
	return best
}

func table(lines string) map[string][]reading {
	symbols := map[string][]reading{}
	for _, line := range strings.Split(strings.TrimSpace(lines), "\n") {
		for _, item := range strings.Split(line, ",") {
			name, sounds, ok := strings.Cut(strings.TrimSpace(item), ":")
			if !ok {
				continue
			}
			for _, name := range strings.Split(name, "/") {
				symbols[name] = append(symbols[name], reading{sounds: strings.Fields(strings.ReplaceAll(sounds, "~", "\u0303"))})
			}
		}
	}
	return symbols
}

var arpabet = &Notation{
	symbols: table(`
aa:ɑ, ae:æ, ah:ʌ, ah:ə, ao:ɔ, aw:a ʊ̯, ax:ə, ay:a ɪ̯, eh:ɛ, er:ɝ, ey:e ɪ̯, ih:ɪ, iy:i, ow:o ʊ̯, oy:ɔ ɪ̯, uh:ʊ, uw:u, a:a, e:e, i:i, o:o, u:u
b:b, ch:tʃ, d:d, dh:ð, dx:ɾ, f:f, g:ɡ, hh:h, h:h, jh:dʒ, j:dʒ, k:k, l:l, m:m, n:n, ng:ŋ, p:p, q:ʔ, r:ɹ, s:s, sh:ʃ, t:t, th:θ, ts:ts, v:v, w:w, y:j, z:z, zh:ʒ`),
	starts: []string{"- ", "-"}, ends: []string{" -", "-"}, separators: " ", spaced: true, trimDigits: true,
}

var xsampa = &Notation{
	symbols: table(`
A:ɑ, Q:ɑ, {:æ, V:ʌ, @:ə, O:ɔ, aU/au:a ʊ̯, aI/ai:a ɪ̯, E:ɛ, e:ɛ, 3:ɝ, eI/ei:e ɪ̯, I:ɪ, i:i, oU:o ʊ̯, o:o ʊ̯, OI/oi:ɔ ɪ̯, U:ʊ, u:u, a:ɑ
b:b, tS/ch:tʃ, d:d, D/dh:ð, dd:ɾ, f:f, g:ɡ, h:h, dZ:dʒ, k:k, l:l, m:m, n:n, N/ng:ŋ, p:p, r:ɹ, s:s, S/sh:ʃ, t:t, T/th:θ, v:v, w:w, j/y:j, z:z, Z/zh:ʒ`),
	starts: []string{"- ", "-"}, ends: []string{" -", "-"}, separators: " ",
}

var vccv = &Notation{
	symbols: table(`
a:ɑ, @:æ, &:æ, u:ʌ, 9:ɔ, 0:ɔ, x:ə, 8:a ʊ̯, I:a ɪ̯, e:ɛ, 3:ɝ, A:e ɪ̯, i:ɪ, 1:ɪ, E:i, O:o ʊ̯, Q:ɔ ɪ̯, 6:ʊ, o:u
b:b, ch:tʃ, d:d, dh:ð, dd:ɾ, f:f, g:ɡ, h:h, hh:h, j:dʒ, k:k, l:l, m:m, n:n, ng:ŋ, p:p, r:ɹ, s:s, sh:ʃ, t:t, th:θ, v:v, w:w, y:j, z:z, zh:ʒ`),
	starts: []string{"-"}, restarted: []string{"_"}, ends: []string{"-"}, separators: " ",
}

var spanish = &Notation{
	symbols: table(`
a:a, e:e̞, i:i, o:o̞, u:u, ya:j a, ye:j e̞, yo:j o̞, yu:j u, wa:w a, we:w e̞, wi:w i, wo:w o̞
p:p, t:t, k:k, ca:k a, co:k o̞, cu:k u, que:k e̞, qui:k i, b:b, v:b, d:d, g:ɡ, gue:ɡ e̞, gui:ɡ i, f:f, z:s, ce:s e̞, ci:s i, s:s, j:x, h:x
ch:tʃ, sh:ʃ, ll:ʝ, y:j, m:m, n:n, nn/ñ/nh/ny:ɲ, ng:ŋ, l:l, r/4:ɾ, rr/R:r, w:w, ts:ts, dz:dz
ia:j a, ie:j e̞, io:j o̞, iu:j u, ua:w a, ue:w e̞, ui:w i, uo:w o̞`),
	starts: []string{"- ", "-"}, ends: []string{" -", " R", "-"}, separators: " ",
}

var portuguese = &Notation{
	symbols: table(`
a:a, 6:ɐ, e:e, E:ɛ, i:i, o:o, O:ɔ, u:u, 6~:ɐ~, e~:e~, i~:i~, o~:o~, u~:u~
p:p, b:b, t:t, d:d, k:k, g:ɡ, tS:tʃ, dZ:dʒ, f:f, v:v, s:s, z:z, S:ʃ, Z:ʒ, R:h, m:m, n:n, N:ŋ, J:ɲ, l:l, L:ʎ, 4:ɾ, r:ɾ, j/y:j, w:w`),
	starts: []string{"- ", "・ ", "-"}, ends: []string{" -", "-"}, separators: " ",
}

var korean = &Notation{
	symbols: table(`
a:a, ae/e:e̞, eo:ʌ, o:o, eu:ɯ, u:u, i:i, eui/ui:ɯ i, si:ɕ i, ssi:ɕ͈ i
g:ɡ̊, d:d̥, b:b̥, j:dʑ, gg/kk:k͈, dd/tt:t͈, bb/pp:p͈, jj:tɕ͈, k/kh:kʰ, t:tʰ, p/ph:pʰ, ch:tɕʰ, s:s, sh:ɕ, ss:s͈, h:h
K:k̚, T:t̚, P:p̚, m:m, n:n, ng:ŋ, l:l, r:ɾ, y:j, w:w, f:f, v:v, z:z`),
	starts: []string{"- ", "-"}, ends: []string{" R", " -", "-"}, separators: " ",
}

var italian = &Notation{
	symbols: table(`
a:a, e:e, i:i, o:o, u:u, 3:ɛ, 5/0:ɔ
p:p, t:t, k:k, b:b, d:d, g:ɡ, ts:ts, dz:dz, ch/tS:tʃ, j/dZ:dʒ, f:f, v:v, s:s, z:z, sh/S:ʃ
m:m, n:n, N:ŋ, ny/gn:ɲ, l:l, ly:ʎ, r:ɾ, R:r, y:j, w:w`),
	starts: []string{"- ", "-"}, ends: []string{" -"}, separators: " ",
}

var cyrillic = &Notation{
	symbols: table(`
а:a, э:ɛ, о:o̞, у:u, ы:ɨ, и:i, е:j e̞, я:j a, ю:j u, ё:j o̞, ь:j
п:p, т:t, к:k, б:b, д:d, г:ɡ, ц:ts, ч:tɕ, ф:f, в:v, с:s, з:z, ш:ʃ, ж:ʒ, щ:ɕ, х:x, м:m, н:n, л:ɫ, р:r, й:j`),
	starts: []string{"- ", "-"}, restarted: []string{"*_", "・ "}, ends: []string{" -", "-"}, separators: " _",
}

var pinyin = &Notation{symbols: pinyinSymbols(), starts: []string{"- "}, restarted: []string{"_"}, ends: []string{" R"}, separators: " ", glideOnset: true}

func pinyinSymbols() map[string][]reading {
	symbols := map[string][]reading{}
	add := func(name, sounds string, penalty float64) {
		symbols[name] = append(symbols[name], reading{strings.Fields(sounds), penalty})
	}
	initials := map[string]string{
		"b": "b̥", "p": "p", "m": "m", "f": "f", "d": "d̥", "t": "t", "n": "n", "l": "l", "g": "ɡ̊", "k": "k", "h": "x", "j": "dʑ", "q": "tɕ", "x": "ɕ",
		"zh": "dʐ", "ch": "tʂ", "sh": "ʂ", "r": "ɻ", "z": "dz", "c": "ts", "s": "s",
	}
	finals := map[string]string{
		"a": "a", "o": "w o", "e": "ɤ", "ai": "a ɪ̯", "ei": "e ɪ̯", "ao": "a ʊ̯", "ou": "o ʊ̯", "an": "a n", "en": "ɘ n", "ang": "ɑ ŋ", "eng": "ɤ ŋ", "ong": "o̞ ŋ",
		"i": "i", "ia": "j a", "ie": "j ɛ", "iao": "j a ʊ̯", "iu": "j o ʊ̯", "ian": "j ɛ n", "in": "i n", "iang": "j ɑ ŋ", "ing": "i ŋ", "iong": "j o̞ ŋ",
		"u": "u", "ua": "w a", "uo": "w o", "uai": "w a ɪ̯", "ui": "w e ɪ̯", "uan": "w a n", "un": "w ɘ n", "uang": "w ɑ ŋ", "v": "y", "ve": "ɥ ɛ", "ue": "ɥ ɛ",
	}
	palatal := map[string]string{"u": "y", "ue": "ɥ ɛ", "uan": "ɥ ɛ n", "un": "y n"}
	for initial, consonant := range initials {
		for final, rhyme := range finals {
			switch {
			case strings.Contains("jqx", initial) && palatal[final] != "":
				rhyme = palatal[final]
			case strings.Contains("jqx", initial) && !strings.ContainsAny(final[:1], "i"):
				continue
			case final == "i" && (initial == "z" || initial == "c" || initial == "s"):
				rhyme = "ɨ"
			case final == "i" && (initial == "zh" || initial == "ch" || initial == "sh" || initial == "r"):
				rhyme = "ʅ"
			}
			add(initial+final, consonant+" "+rhyme, 0)
			if glide, rest, ok := strings.Cut(rhyme, " "); ok && (glide == "w" || glide == "j") {
				penalty := .25
				switch final {
				case "o":
					penalty = 0
				case "uo":
					penalty = .12
				}
				add(initial+final, consonant+" "+rest, penalty)
			}
		}
		add(initial+"y", consonant, .02)
		add(initial+"w", consonant, .03)
		add(initial, consonant, 0)
	}
	for name, sounds := range map[string]string{
		"a": "a", "o": "o", "e": "ɤ", "ai": "a ɪ̯", "ei": "e ɪ̯", "ao": "a ʊ̯", "ou": "o ʊ̯", "an": "a n", "en": "ɘ n", "ang": "ɑ ŋ", "eng": "ɤ ŋ", "er": "ɚ", "ong": "o̞ ŋ",
		"i": "i", "u": "u", "v": "y", "in": "i n", "ing": "i ŋ", "vn": "y n", "e0": "ɛ", "en0": "ɛ n", "i0": "ɨ", "ir": "ʅ", "y": "j", "w": "w",
		"ya": "j a", "yo": "j o", "ye": "j ɛ", "yao": "j a ʊ̯", "you": "j o ʊ̯", "yan": "j ɛ n", "yang": "j ɑ ŋ", "yong": "j o̞ ŋ", "yue": "ɥ ɛ", "yuan": "ɥ ɛ n", "yun": "y n",
		"wa": "w a", "wo": "w o", "wai": "w a ɪ̯", "wei": "w e ɪ̯", "wan": "w a n", "wen": "w ɘ n", "wang": "w ɑ ŋ", "weng": "w ɤ ŋ",
	} {
		symbols[name] = []reading{{sounds: strings.Fields(sounds)}}
	}
	for name, sounds := range map[string]string{"yi": "j i", "yin": "j i n", "ying": "j i ŋ", "yu": "ɥ y", "wu": "w u"} {
		_, plain, _ := strings.Cut(sounds, " ")
		add(name, sounds, 0)
		add(name, plain, 0)
	}
	return symbols
}

var kana = &Notation{
	symbols: kanaSymbols(), starts: []string{"- "}, ends: []string{" R", " -"}, separators: " ", glideOnset: true, syllables: true, normalize: hiragana,
}

func hiragana(name string) string {
	return strings.ReplaceAll(strings.Map(linguistics.ToHiragana, name), "う゛", "ゔ")
}

var palatalized = map[string]float64{"t j": .3, "d j": .3, "z j": .2, "s j": .05}

var foreign = map[string]float64{"とぅ": .05, "どぅ": .05}

func kanaSymbols() map[string][]reading {
	symbols := map[string][]reading{}
	add := func(name, sounds string, penalty float64) {
		symbols[name] = append(symbols[name], reading{strings.Fields(sounds), penalty})
	}
	vowels := []string{"a", "i", "ɯ", "e̞", "o̞"}
	for _, row := range []struct{ consonants, kana string }{
		{"", "あ い う え お"}, {"k", "か き く け こ"}, {"k j", "きゃ き きゅ きぇ きょ"}, {"ɡ", "が ぎ ぐ げ ご"}, {"ɡ j", "ぎゃ ぎ ぎゅ ぎぇ ぎょ"},
		{"s", "さ すぃ す せ そ"}, {"ʃ/ʃ j/s j", "しゃ し しゅ しぇ しょ"}, {"z", "ざ ずぃ ず ぜ ぞ"}, {"dʒ/dʒ j/ʒ/z j/d j", "じゃ じ じゅ じぇ じょ"},
		{"t", "た てぃ とぅ て と"}, {"tʃ/tʃ j/t j", "ちゃ ち ちゅ ちぇ ちょ"}, {"ts", "つぁ つぃ つ つぇ つぉ"}, {"d", "だ でぃ どぅ で ど"},
		{"n", "な に ぬ ね の"}, {"ɲ/n j", "にゃ に にゅ にぇ にょ"}, {"h", "は ひ ふ へ ほ"}, {"ç/h j", "ひゃ ひ ひゅ ひぇ ひょ"}, {"f/ɸ", "ふぁ ふぃ ふ ふぇ ふぉ"},
		{"b", "ば び ぶ べ ぼ"}, {"b j", "びゃ び びゅ びぇ びょ"}, {"p", "ぱ ぴ ぷ ぺ ぽ"}, {"p j", "ぴゃ ぴ ぴゅ ぴぇ ぴょ"},
		{"m", "ま み む め も"}, {"m j", "みゃ み みゅ みぇ みょ"}, {"j", "や - ゆ いぇ よ"}, {"ɾ", "ら り る れ ろ"}, {"ɾ j", "りゃ り りゅ りぇ りょ"},
		{"w", "わ うぃ - うぇ うぉ"}, {"v", "ゔぁ ゔぃ ゔ ゔぇ ゔぉ"},
	} {
		for index, kana := range strings.Fields(row.kana) {
			if kana == "-" {
				continue
			}
			for _, consonants := range strings.Split(row.consonants, "/") {
				add(kana, consonants+" "+vowels[index], palatalized[consonants]+foreign[kana])
			}
		}
	}
	add("ん", "ɴ", 0)
	add("い", "j i", .05)
	add("う", "w ɯ", .05)
	for name, sound := range map[string]string{"a": "a", "i": "i", "u": "ɯ", "e": "e̞", "o": "o̞", "n": "ɴ"} {
		symbols[name] = []reading{{sounds: []string{sound}}}
	}
	for name, sounds := range map[string]string{
		"k": "k", "ky": "k j", "g": "ɡ", "gy": "ɡ j", "s": "s", "sh": "ʃ", "z": "z", "j": "dʒ", "t": "t", "ch": "tʃ", "ts": "ts", "d": "d", "ny": "n j", "h": "h", "hy": "ç",
		"f": "f", "b": "b", "by": "b j", "p": "p", "py": "p j", "m": "m", "my": "m j", "y": "j", "r": "ɾ", "ry": "ɾ j", "w": "w", "v": "v",
	} {
		add(name, sounds, .005)
	}
	return symbols
}
