package phonemizer

import (
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phonetics"
)

type phoneSounds []string

func appendSounds(sounds []speechSound, phone int, nucleus bool, ipa ...string) []speechSound {
	for i, symbol := range ipa {
		sounds = append(sounds, speechSound{ipa: symbol, phone: phone, end: phone, part: float64(i) / float64(len(ipa)), nucleus: nucleus && i == 0})
	}
	return sounds
}

var englishVowels = map[string]phoneSounds{
	"aa": {"ɑ"}, "ae": {"æ"}, "ah": {"ʌ"}, "ao": {"ɔ"}, "aw": {"a", "ʊ̯"}, "ax": {"ə"}, "ay": {"a", "ɪ̯"}, "eh": {"ɛ"}, "er": {"ɝ"}, "ey": {"e", "ɪ̯"},
	"ih": {"ɪ"}, "iy": {"i"}, "ow": {"o", "ʊ̯"}, "oy": {"ɔ", "ɪ̯"}, "uh": {"ʊ"}, "uw": {"u"},
}

func englishSounds(morae []linguistics.Mora) []speechSound {
	var sounds []speechSound
	index := 0
	for i, mora := range morae {
		for k, phone := range mora.Phones {
			linked := k+1 == len(mora.Phones) && i+1 < len(morae) && morae[i+1].Phones[0].Role == "nucleus"
			ipa := englishVowels[phone.Symbol]
			if phone.Role != "nucleus" {
				ipa = phoneSounds{linguistics.ConsonantSound(linguistics.LanguageEnglish, phone.Symbol)}
			}
			switch {
			case phone.Symbol == "ah" && mora.StressKnown && mora.Stress == 0:
				ipa = phoneSounds{"ə"}
			case phone.Role == "coda" && !linked && phone.Symbol == "l":
				ipa = phoneSounds{"ɫ"}
			case phone.Role == "coda" && !linked && phone.Symbol == "r":
				ipa = phoneSounds{"ɚ"}
			}
			sounds = appendSounds(sounds, index, phone.Role == "nucleus", ipa...)
			index++
		}
	}
	return sounds
}

var (
	japaneseVowels = map[string]string{"a": "a", "i": "i", "u": "ɯ", "e": "e̞", "o": "o̞"}
	japaneseNasals = map[string]string{
		"p": "m", "b": "m", "m": "m", "t": "n", "d": "n", "n": "n", "r": "n", "z": "n", "ts": "n", "ch": "n", "j": "n", "k": "ŋ", "g": "ŋ",
	}
)

const frontedVowel = .05

func japaneseSounds(morae []linguistics.Mora) []speechSound {
	var sounds []speechSound
	index, held := 0, -1
	for i, mora := range morae {
		first := index
		index += len(mora.Phones)
		last := index - 1
		if mora.Vowel == "cl" || len(mora.Phones) == 0 {
			if held < 0 && len(mora.Phones) > 0 {
				held = first
			}
			continue
		}
		onset, vowel := mora.Phones[:len(mora.Phones)-1], mora.Phones[last-first]
		if previous := len(sounds) - 1; len(onset) == 0 && held < 0 && previous >= 0 &&
			(vowel.Role == "coda" || sounds[previous].ipa == japaneseVowels[vowel.Symbol]) {
			sounds[previous].end = last
			continue
		}
		if mora.Vowel == "n" {
			nasal, moraic := "ŋ", true
			if i+1 < len(morae) && len(morae[i+1].Phones) > 1 {
				if ipa := japaneseNasals[morae[i+1].Phones[0].Symbol]; ipa != "" {
					nasal, moraic = ipa, false
				}
			}
			sounds, held = append(sounds, speechSound{ipa: nasal, phone: first, end: last, coda: true, moraic: moraic}), -1
			continue
		}
		for k, phone := range onset {
			sounds = append(sounds, speechSound{ipa: linguistics.ConsonantSound(linguistics.LanguageJapanese, phone.Symbol), phone: first + k, end: first + k})
		}
		consonant := ""
		if len(onset) > 0 {
			consonant = onset[len(onset)-1].Symbol
			at := len(sounds) - len(onset)
			if onset[0].Symbol == "n" && consonant == "y" {
				sounds = sounds[:at+1]
				sounds[at].ipa, sounds[at].end = "ɲ", last-1
			}
			if consonant == "sh" {
				sounds[at].split = phoneSounds{"s", "j"}
				if vowel.Symbol == "i" {
					sounds[at].split = phoneSounds{"s"}
				}
			}
			if held >= 0 {
				sounds[at].phone = held
			}
			if consonant == "s" && vowel.Symbol == "u" && i+1 == len(morae) {
				sounds[at].end = last
				continue
			}
		}
		held = -1
		sound := speechSound{ipa: japaneseVowels[vowel.Symbol], phone: last, end: last, nucleus: true}
		if vowel.Symbol == "u" {
			switch consonant {
			case "s", "ts", "z":
				sound.variant = "ɨ"
			case "r", "y", "n":
				sound.variant, sound.variance = "y", frontedVowel
			}
		}
		sounds = append(sounds, sound)
	}
	return sounds
}

var soundCategories = map[string][]string{
	linguistics.LanguageJapanese: {
		"a", "i", "ɯ", "e̞", "o̞",
		"k", "ɡ", "s", "ɕ", "z", "dʑ", "t", "tɕ", "ts", "d", "n", "h", "ɸ", "b", "p", "m", "j", "ɾ", "w",
	},
}

var spanishIPA = map[string]string{"e": "e̞", "o": "o̞", "β̞": "b", "ð̞": "d", "ɣ̞": "ɡ", "ʝ̞": "ʝ"}

func spanishSounds(morae []linguistics.Mora) []speechSound {
	sounds := syllableSounds(morae)
	for i, sound := range sounds {
		if ipa, ok := spanishIPA[sound.ipa]; ok {
			sounds[i].ipa = ipa
		}
	}
	return sounds
}

var koreanIPA = map[string]string{"k": "ɡ̊", "t": "d̥", "p": "b̥", "tɕ": "dʑ", "ɰ": "ɯ", "ʌ": "ɔ", "e": "e̞"}

func koreanSounds(morae []linguistics.Mora) []speechSound {
	sounds := syllableSounds(morae)
	index := 0
	for _, mora := range morae {
		for _, phone := range mora.Phones {
			if ipa, ok := koreanIPA[phone.Symbol]; ok {
				sounds[index].ipa = ipa
			}
			sounds[index].coda = phone.Role == "coda"
			index++
		}
	}
	return sounds
}

func syllableSounds(morae []linguistics.Mora) []speechSound {
	var sounds []speechSound
	index := 0
	for _, mora := range morae {
		for _, phone := range mora.Phones {
			ipa := phoneSounds{linguistics.ConsonantSound(mora.Language, phone.Symbol)}
			if symbol, nasal := strings.CutSuffix(phone.Symbol, "\u0303"); phone.Role == "coda" && phonetics.IsGlide(symbol) {
				ipa = phoneSounds{map[string]string{"j": "ɪ̯", "w": "ʊ̯"}[symbol]}
				if nasal {
					ipa[0] += "\u0303"
				}
			}
			sounds = appendSounds(sounds, index, phone.Role == "nucleus", ipa...)
			index++
		}
	}
	return sounds
}

var chineseIPA = map[string]phoneSounds{
	"b": {"b̥"}, "p": {"p"}, "m": {"m"}, "f": {"f"}, "d": {"d̥"}, "t": {"t"}, "n": {"n"}, "l": {"l"}, "g": {"ɡ̊"}, "k": {"k"}, "h": {"x"}, "j": {"dʑ"}, "q": {"tɕ"}, "x": {"ɕ"},
	"zh": {"dʐ"}, "ch": {"tʂ"}, "sh": {"ʂ"}, "r": {"ɻ"}, "z": {"dz"}, "c": {"ts"}, "s": {"s"}, "y": {"j"}, "w": {"w"},
}

func chineseSounds(morae []linguistics.Mora) []speechSound {
	var sounds []speechSound
	index := 0
	for _, mora := range morae {
		coda := ""
		if last := mora.Phones[len(mora.Phones)-1]; last.Role == "coda" {
			coda = last.Symbol
		}
		for k, phone := range mora.Phones {
			var ipa phoneSounds
			switch phone.Role {
			case "onset":
				ipa = chineseIPA[phone.Symbol]
			case "medial":
				ipa = phoneSounds{map[string]string{"i": "j", "u": "w", "v": "ɥ"}[phone.Symbol]}
			case "offglide":
				ipa = phoneSounds{map[string]string{"i": "ɪ̯", "u": "ʊ̯"}[phone.Symbol]}
			case "coda":
				ipa = phoneSounds{map[string]string{"n": "n", "ng": "ŋ"}[phone.Symbol]}
			default:
				before := ""
				if k > 0 {
					before = mora.Phones[k-1].Symbol
				}
				next := ""
				if k+1 < len(mora.Phones) {
					next = mora.Phones[k+1].Symbol
				}
				ipa = phoneSounds{chineseVowel(phone.Symbol, before, next, coda)}
			}
			sounds = appendSounds(sounds, index, phone.Role == "nucleus", ipa...)
			sounds[len(sounds)-1].coda = phone.Role == "coda"
			index++
		}
	}
	return sounds
}

func chineseVowel(symbol, before, next, coda string) string {
	front := before == "i" || before == "v" || before == "y"
	switch symbol {
	case "a":
		if front && coda == "n" {
			return "ɛ"
		}
		if coda == "ng" {
			return "ɑ"
		}
		return "a"
	case "i":
		switch before {
		case "z", "c", "s":
			return "ɨ"
		case "zh", "ch", "sh", "r":
			return "ʅ"
		}
		return "i"
	case "e":
		switch {
		case front:
			return "ɛ"
		case next == "i":
			return "e"
		case coda == "n":
			return "ɘ"
		}
		return "ɤ"
	case "v":
		return "y"
	case "er":
		return "ɚ"
	case "o":
		if coda == "ng" {
			return "o̞"
		}
		return "o"
	}
	return symbol
}

var splitSounds = map[string]phoneSounds{"ɲ": {"n", "j"}, "ʎ": {"l", "j"}, "tʃ": {"t", "ʃ"}, "dʒ": {"d", "ʒ"}, "ts": {"t", "s"}}

const missingSound = .15

func (s *unitSelector) closes(ipa string) bool {
	for target := range s.closing {
		if phonetics.Distance(ipa, target) < missingSound {
			return true
		}
	}
	return false
}

func (s *unitSelector) adapt(sounds []speechSound) []speechSound {
	missing := func(ipa string) bool {
		for _, target := range s.sounds {
			if phonetics.Distance(ipa, target) < missingSound {
				return false
			}
		}
		return true
	}
	nasalVowels := slices.ContainsFunc(s.sounds, phonetics.IsNasalVowel)
	liquids := missing("l") && missing("ɹ")
	var result []speechSound
	closure := -1
	for i, sound := range sounds {
		if phonetics.IsUnreleased(sound.ipa) && !s.closes(sound.ipa) {
			closure = sound.phone
			continue
		}
		if closure >= 0 {
			sound.phone, closure = closure, -1
		}
		split := sound.split
		if split == nil {
			split = splitSounds[sound.ipa]
		}
		switch plain, nasal := strings.CutSuffix(sound.ipa, "\u0303"); {
		case nasal && !nasalVowels:
			sound.ipa = plain
			last := i+1 == len(sounds) || !phonetics.IsNasalVowel(sounds[i+1].ipa) && !phonetics.IsNasal(sounds[i+1].ipa)
			result = append(result, sound)
			if last {
				result = append(result, speechSound{ipa: "ŋ", phone: sound.phone, end: sound.end, part: (1 + sound.part) / 2})
			}
		case sound.ipa == "ɹ" && liquids:
			sound.ipa = "w"
			result = append(result, sound)
		case split != nil && missing(sound.ipa):
			if len(split) == 1 {
				sound.ipa = split[0]
				result = append(result, sound)
				continue
			}
			if sound.end > sound.phone {
				result = append(result, speechSound{ipa: split[0], phone: sound.phone, end: sound.end - 1}, speechSound{ipa: split[1], phone: sound.end, end: sound.end})
				continue
			}
			result = appendSounds(result, sound.phone, sound.nucleus, split...)
		default:
			result = append(result, sound)
		}
	}
	return result
}
