package es

import "github.com/yh2237/UtauTTS/internal/linguistics"

var phoneSymbols = map[rune]string{'I': "aj", 'W': "aw", 'A': "ej", 'ɛ': "e", 'ʊ': "w", 'ɪ': "j"}

func syllablePhones(mora linguistics.Mora) []linguistics.Phone {
	var phones []linguistics.Phone
	for _, r := range mora.Consonant {
		phones = append(phones, linguistics.Phone{Symbol: string(r), Role: "onset"})
	}
	for _, r := range mora.Vowel {
		symbols := phoneSymbols[r]
		if symbols == "" {
			symbols = string(r)
		}
		for _, symbol := range symbols {
			role := "coda"
			switch symbol {
			case 'a', 'e', 'i', 'o', 'u':
				role = "nucleus"
			}
			phones = append(phones, linguistics.Phone{Symbol: string(symbol), Role: role})
		}
	}
	return phones
}
