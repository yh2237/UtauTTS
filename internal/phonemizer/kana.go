package phonemizer

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type kanaPhonemizer struct {
	id, language string
	sounds       func(morae []linguistics.Mora) []kanaSound
}

func (p kanaPhonemizer) ID() string       { return p.id }
func (p kanaPhonemizer) Language() string { return p.language }

type kanaSound struct {
	row, vowel string
	phone      int
	part       float64
	nucleus    bool
}

func (p kanaPhonemizer) Aliases(utterance linguistics.Utterance, config voicebank.AliasConfig) ([]voicebank.AliasHints, error) {
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	for start := 0; start < len(morae); {
		if morae[start].Pause {
			start++
			continue
		}
		end := start
		for end < len(morae) && !morae[end].Pause {
			end++
		}
		b := kanaBuilder{has: config.Has}
		b.build(p.sounds(morae[start:end]))
		assignPieces(hints[start:end], morae[start:end], b.pieces)
		start = end
	}
	return hints, nil
}

type kanaBuilder struct {
	has      func(string) bool
	pieces   []aliasPiece
	previous string
}

func (b *kanaBuilder) names(kana string) []string {
	return voicebank.KanaAliases(kana, b.previous, b.previous == "")
}

func (b *kanaBuilder) available(kana string) bool {
	if kana == "" {
		return false
	}
	for _, name := range b.names(kana) {
		if b.has(name) {
			return true
		}
	}
	return false
}

func (b *kanaBuilder) add(kana, previous string, first, boundary, last int, part float64) {
	b.pieces = append(b.pieces, aliasPiece{names: b.names(kana), first: first, boundary: boundary, last: last, part: part})
	b.previous = previous
}

func (b *kanaBuilder) build(sounds []kanaSound) {
	for i := 0; i < len(sounds); i++ {
		s := sounds[i]
		if s.vowel != "" {
			if s.vowel == b.previous && s.part == 0 && !s.nucleus {
				b.pieces[len(b.pieces)-1].last = s.phone
				continue
			}
			b.add(kanaRows[""][s.vowel], s.vowel, s.phone, s.phone, s.phone, s.part)
			continue
		}
		if i+1 < len(sounds) && sounds[i+1].vowel != "" && s.row != "ng" {
			next := sounds[i+1]
			b.syllable(s.row, next.vowel, s.phone, next.phone, next.phone)
			i++
			continue
		}
		if i+2 < len(sounds) && sounds[i+1].row == "y" && sounds[i+2].vowel != "" {
			row, ok := kanaPalatal[s.row]
			if kana := kanaRows[row][sounds[i+2].vowel]; ok && b.available(kana) {
				b.add(kana, sounds[i+2].vowel, s.phone, sounds[i+1].phone, sounds[i+2].phone, 0)
				i += 2
				continue
			}
			b.syllable(s.row, "i", s.phone, sounds[i+1].phone, sounds[i+1].phone)
			i++
			continue
		}
		switch s.row {
		case "m", "n", "ng":
			if b.previous != "" && b.previous != "n" {
				b.add("ん", "n", s.phone, s.phone, s.phone, s.part)
				continue
			}
		}
		b.consonant(s.row, s.phone)
	}
}

func (b *kanaBuilder) syllable(row, vowel string, first, boundary, last int) {
	kana := kanaRows[row][vowel]
	if b.available(kana) {
		b.add(kana, vowel, first, boundary, last, 0)
		return
	}
	switch row {
	case "y", "w":
		glide := map[string]string{"y": "i", "w": "u"}[row]
		if b.previous != glide {
			b.add(kanaRows[""][glide], glide, first, first, first, 0)
		}
	default:
		b.consonant(row, first)
	}
	b.add(kanaRows[""][vowel], vowel, boundary, boundary, last, 0)
}

func (b *kanaBuilder) consonant(row string, phone int) {
	b.add(kanaCarriers[row], "", phone, phone+1, phone, 0)
}

var kanaPalatal = map[string]string{"k": "ky", "g": "gy", "n": "ny", "h": "hy", "b": "by", "p": "py", "m": "my", "r": "ry", "s": "sh", "sh": "sh", "z": "j", "j": "j", "t": "ch", "ch": "ch", "d": "j"}

var kanaCarriers = map[string]string{
	"k": "く", "g": "ぐ", "s": "す", "sh": "し", "z": "ず", "j": "じ", "t": "と", "ch": "ち", "ts": "つ", "d": "ど", "n": "ぬ", "h": "ほ",
	"f": "ふ", "b": "ぶ", "p": "ぷ", "m": "む", "r": "る", "w": "う", "y": "い", "v": "ゔ", "ng": "ん", "ny": "に",
}

func kanaRow(a, i, u, e, o string) map[string]string {
	return map[string]string{"a": a, "i": i, "u": u, "e": e, "o": o}
}

var kanaRows = map[string]map[string]string{
	"":   kanaRow("あ", "い", "う", "え", "お"),
	"k":  kanaRow("か", "き", "く", "け", "こ"),
	"ky": kanaRow("きゃ", "き", "きゅ", "きぇ", "きょ"),
	"g":  kanaRow("が", "ぎ", "ぐ", "げ", "ご"),
	"gy": kanaRow("ぎゃ", "ぎ", "ぎゅ", "ぎぇ", "ぎょ"),
	"s":  kanaRow("さ", "すぃ", "す", "せ", "そ"),
	"sh": kanaRow("しゃ", "し", "しゅ", "しぇ", "しょ"),
	"z":  kanaRow("ざ", "ずぃ", "ず", "ぜ", "ぞ"),
	"j":  kanaRow("じゃ", "じ", "じゅ", "じぇ", "じょ"),
	"t":  kanaRow("た", "てぃ", "とぅ", "て", "と"),
	"ch": kanaRow("ちゃ", "ち", "ちゅ", "ちぇ", "ちょ"),
	"ts": kanaRow("つぁ", "つぃ", "つ", "つぇ", "つぉ"),
	"d":  kanaRow("だ", "でぃ", "どぅ", "で", "ど"),
	"n":  kanaRow("な", "に", "ぬ", "ね", "の"),
	"ny": kanaRow("にゃ", "に", "にゅ", "にぇ", "にょ"),
	"h":  kanaRow("は", "ひ", "ふ", "へ", "ほ"),
	"hy": kanaRow("ひゃ", "ひ", "ひゅ", "ひぇ", "ひょ"),
	"f":  kanaRow("ふぁ", "ふぃ", "ふ", "ふぇ", "ふぉ"),
	"b":  kanaRow("ば", "び", "ぶ", "べ", "ぼ"),
	"by": kanaRow("びゃ", "び", "びゅ", "びぇ", "びょ"),
	"p":  kanaRow("ぱ", "ぴ", "ぷ", "ぺ", "ぽ"),
	"py": kanaRow("ぴゃ", "ぴ", "ぴゅ", "ぴぇ", "ぴょ"),
	"m":  kanaRow("ま", "み", "む", "め", "も"),
	"my": kanaRow("みゃ", "み", "みゅ", "みぇ", "みょ"),
	"y":  kanaRow("や", "い", "ゆ", "いぇ", "よ"),
	"r":  kanaRow("ら", "り", "る", "れ", "ろ"),
	"ry": kanaRow("りゃ", "り", "りゅ", "りぇ", "りょ"),
	"w":  kanaRow("わ", "うぃ", "う", "うぇ", "うぉ"),
	"v":  kanaRow("ゔぁ", "ゔぃ", "ゔ", "ゔぇ", "ゔぉ"),
}

var englishKanaRows = map[string]string{
	"b": "b", "ch": "ch", "d": "d", "dh": "z", "dx": "r", "f": "f", "g": "g", "hh": "h", "jh": "j", "k": "k", "l": "r", "m": "m", "n": "n", "ng": "ng",
	"p": "p", "r": "w", "s": "s", "sh": "sh", "t": "t", "th": "s", "v": "v", "w": "w", "y": "y", "z": "z", "zh": "j",
}

var englishKanaVowels = map[string]string{
	"aa": "a", "ae": "a", "ah": "a", "ax": "a", "ao": "o", "aw": "au", "ay": "ai", "eh": "e", "er": "u", "ey": "ei",
	"ih": "e", "iy": "i", "ow": "ou", "oy": "oi", "uh": "u", "uw": "u",
}

func englishKanaSounds(morae []linguistics.Mora) []kanaSound {
	var sounds []kanaSound
	index := 0
	for i, mora := range morae {
		for k, phone := range mora.Phones {
			linked := k+1 == len(mora.Phones) && i+1 < len(morae) && morae[i+1].Phones[0].Role == "nucleus"
			vowels, vowel := englishKanaVowels[phone.Symbol]
			switch {
			case vowel:
				for k, v := range vowels {
					sounds = append(sounds, kanaSound{vowel: string(v), phone: index, part: float64(k) / 2, nucleus: k == 0})
				}
			case phone.Role == "coda" && !linked && (phone.Symbol == "l" || phone.Symbol == "r"):
				sounds = append(sounds, kanaSound{vowel: "u", phone: index})
			case englishKanaRows[phone.Symbol] != "":
				sounds = append(sounds, kanaSound{row: englishKanaRows[phone.Symbol], phone: index})
			}
			index++
		}
	}
	return sounds
}

var spanishKanaRows = map[string]string{
	"p": "p", "t": "t", "k": "k", "b": "b", "β": "b", "d": "d", "ð": "d", "ɡ": "g", "ɣ": "g", "f": "f", "θ": "s", "s": "s", "x": "h", "ʧ": "ch",
	"ʝ": "y", "ʎ": "y", "m": "m", "n": "n", "ŋ": "ng", "ɲ": "ny", "l": "r", "ɾ": "r", "r": "r", "w": "w", "j": "y",
}

func spanishKanaSounds(morae []linguistics.Mora) []kanaSound {
	var sounds []kanaSound
	index, previous := 0, ""
	for _, mora := range morae {
		for _, phone := range mora.Phones {
			vowel, row := spanishVowel(phone.Symbol), spanishKanaRows[phone.Symbol]
			switch {
			case phone.Role != "onset" && vowel != "":
				sounds = append(sounds, kanaSound{vowel: vowel, phone: index, nucleus: phone.Role == "nucleus"})
			case row == "y" && phone.Symbol != "j" && spanishVowel(previous) == "":
				sounds = append(sounds, kanaSound{row: "j", phone: index})
			case row != "":
				sounds = append(sounds, kanaSound{row: row, phone: index})
			}
			index, previous = index+1, phone.Symbol
		}
	}
	return sounds
}

var portugueseKanaRows = map[string]string{
	"p": "p", "t": "t", "k": "k", "b": "b", "d": "d", "ɡ": "g", "ʧ": "ch", "ʤ": "j", "f": "f", "v": "v", "s": "s", "z": "z", "ʃ": "sh", "ʒ": "j",
	"x": "h", "m": "m", "n": "n", "ɲ": "ny", "l": "r", "ʎ": "ry", "ɾ": "r", "w": "w", "j": "y",
}

var portugueseKanaVowels = map[string]string{"a": "a", "ɐ": "a", "e": "e", "ɛ": "e", "i": "i", "o": "o", "ɔ": "o", "u": "u", "j": "i", "w": "u"}

func portugueseKanaSounds(morae []linguistics.Mora) []kanaSound {
	var phones []linguistics.Phone
	for _, mora := range morae {
		phones = append(phones, mora.Phones...)
	}
	var sounds []kanaSound
	for i, phone := range phones {
		symbol, nasal := strings.CutSuffix(phone.Symbol, "\u0303")
		if phone.Role == "onset" || portugueseKanaVowels[symbol] == "" {
			sounds = append(sounds, kanaSound{row: portugueseKanaRows[symbol], phone: i})
			continue
		}
		sounds = append(sounds, kanaSound{vowel: portugueseKanaVowels[symbol], phone: i, nucleus: phone.Role == "nucleus"})
		if nasal && (i+1 == len(phones) || portugueseKanaVowels[strings.TrimSuffix(phones[i+1].Symbol, "\u0303")] == "") {
			sounds = append(sounds, kanaSound{row: "ng", phone: i, part: 0.5})
		}
	}
	return sounds
}

var chineseKanaRows = map[string]string{
	"b": "b", "p": "p", "m": "m", "f": "f", "d": "d", "t": "t", "n": "n", "l": "r", "g": "g", "k": "k", "h": "h",
	"j": "j", "q": "ch", "x": "sh", "zh": "j", "ch": "ch", "sh": "sh", "r": "r", "z": "z", "c": "ts", "s": "s", "y": "y", "w": "w",
}

func chineseKanaSounds(morae []linguistics.Mora) []kanaSound {
	var sounds []kanaSound
	index := 0
	for _, mora := range morae {
		coda := ""
		if last := mora.Phones[len(mora.Phones)-1]; last.Role == "coda" {
			coda = last.Symbol
		}
		for k, phone := range mora.Phones {
			switch phone.Role {
			case "onset":
				sounds = append(sounds, kanaSound{row: chineseKanaRows[phone.Symbol], phone: index})
			case "coda":
				sounds = append(sounds, kanaSound{row: "ng", phone: index})
			default:
				front := mora.Consonant == "y"
				if k > 0 {
					front = front || mora.Phones[k-1].Symbol == "i" || mora.Phones[k-1].Symbol == "v"
				}
				vowel := chineseKanaVowel(mora.Consonant, phone.Symbol, coda, front)
				next := ""
				if k+1 < len(mora.Phones) {
					next = mora.Phones[k+1].Symbol
				}
				switch {
				case vowel == "er":
					sounds = append(sounds, kanaSound{vowel: "a", phone: index, nucleus: true}, kanaSound{vowel: "u", phone: index, part: 0.5})
				case phone.Role == "medial" && phone.Symbol == "i" && k > 0 && (next == "a" && coda != "n" || next == "o"):
					sounds = append(sounds, kanaSound{row: "y", phone: index})
				default:
					sounds = append(sounds, kanaSound{vowel: vowel, phone: index, nucleus: phone.Role == "nucleus"})
				}
			}
			index++
		}
	}
	return sounds
}

func chineseKanaVowel(consonant, symbol, coda string, front bool) string {
	switch symbol {
	case "a":
		if front && coda == "n" {
			return "e"
		}
		return "a"
	case "o":
		return "o"
	case "u", "v":
		return "u"
	case "i":
		switch consonant {
		case "z", "c", "s":
			return "u"
		}
		return "i"
	case "e":
		if front || coda == "n" {
			return "e"
		}
		return "o"
	case "er":
		return "er"
	}
	return "a"
}
