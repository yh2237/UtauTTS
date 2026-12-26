package pt

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

const tilde = '\u0303'

var phoneSymbols = map[rune]string{
	'I': "aj", 'Y': "ɔj", 'W': "aw", 'A': "ej", 'O': "ow", 'æ': "ɐ", 'y': "i", 'ʊ': "u", 'ɪ': "i",
	'õ': "o\u0303", 'ĩ': "i\u0303", 'ũ': "u\u0303", 'ẽ': "e\u0303", 'r': "ɾ", 'l': "w", 'ə': "", 'ː': "",
}

func syllablePhones(mora linguistics.Mora) []linguistics.Phone {
	var phones []linguistics.Phone
	add := func(symbol, role string) { phones = append(phones, linguistics.Phone{Symbol: symbol, Role: role}) }
	onset := []rune(mora.Consonant)
	for i, r := range onset {
		switch {
		case r == 'j' && i > 0 && onset[i-1] == 'l':
			phones[len(phones)-1].Symbol = "ʎ"
		case mora.Vowel == "" && i == len(onset)-1 && r == 'j':
			add("i", "nucleus")
		case mora.Vowel == "" && i == len(onset)-1 && r == 'w':
			add("u", "nucleus")
		case r == 'r':
			add("ɾ", "onset")
		default:
			add(string(r), "onset")
		}
	}
	nucleus := -1
	nasalize := func() {
		if last := len(phones) - 1; nucleus >= 0 && !strings.ContainsRune(phones[last].Symbol, tilde) {
			phones[last].Symbol += string(tilde)
		}
	}
	rime := []rune(mora.Vowel)
	for i, r := range rime {
		symbols, ok := phoneSymbols[r]
		if !ok {
			symbols = string(r)
		}
		switch {
		case r == tilde:
			nasalize()
		case r == 'A' && i+1 < len(rime) && (rime[i+1] == 'ŋ' || rime[i+1] == 'm'):
			add("e", "nucleus")
			nucleus = len(phones) - 1
		case (r == 'ŋ' || r == 'm') && nucleus >= 0:
			nasalize()
			if r == 'ŋ' && rime[i-1] == 'A' && mora.WordEnd {
				add("j\u0303", "coda")
			}
		default:
			for _, symbol := range []rune(symbols) {
				switch {
				case symbol == tilde:
					nasalize()
				case nucleus < 0 && strings.ContainsRune("aɐeɛioɔu", symbol):
					add(string(symbol), "nucleus")
					nucleus = len(phones) - 1
				case nucleus >= 0 && (symbol == 'i' || symbol == 'u' || symbol == 'j' || symbol == 'w'):
					glide := map[rune]string{'i': "j", 'j': "j", 'u': "w", 'w': "w"}[symbol]
					if strings.ContainsRune(phones[len(phones)-1].Symbol, tilde) {
						glide += string(tilde)
					}
					add(glide, "coda")
				default:
					add(string(symbol), "coda")
				}
			}
		}
	}
	return phones
}
