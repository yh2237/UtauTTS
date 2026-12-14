package en

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"strings"
	"sync"
)

//go:embed lexicon/us_gold.json.gz
var misakiGoldDictionary []byte

//go:embed lexicon/us_silver.json.gz
var misakiSilverDictionary []byte

func MisakiDictionaries() (gold, silver []byte, err error) {
	if gold, err = gunzip(misakiGoldDictionary); err != nil {
		return nil, nil, err
	}
	if silver, err = gunzip(misakiSilverDictionary); err != nil {
		return nil, nil, err
	}
	return gold, silver, nil
}

func gunzip(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

var (
	misakiGoldOnce  sync.Once
	misakiGoldWords map[string]string
	misakiGoldError error
)

// Standalone function-word defaults matching natural General American speech.
var misakiFunctionDefaults = map[string]string{
	"a":   "AH0",
	"an":  "AH0 N",
	"the": "DH AH0",
	"to":  "T UW0",
	"i":   "AY1",
}

func lookupMisakiGold(word string) (string, error) {
	misakiGoldOnce.Do(func() {
		misakiGoldWords, misakiGoldError = loadMisakiGold(misakiGoldDictionary)
	})
	if misakiGoldError != nil {
		return "", misakiGoldError
	}
	lower := strings.ToLower(word)
	if phones, ok := misakiFunctionDefaults[lower]; ok && word != "A" {
		return phones, nil
	}
	if ipa := misakiGoldWords[word]; ipa != "" {
		if phones := misakiToARPAbet(ipa); phones != "" {
			return phones, nil
		}
	}
	if word != lower {
		if ipa := misakiGoldWords[lower]; ipa != "" {
			if phones := misakiToARPAbet(ipa); phones != "" {
				return phones, nil
			}
		}
	}
	return "", nil
}

func loadMisakiGold(data []byte) (map[string]string, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(reader).Decode(&raw); err != nil {
		return nil, err
	}
	words := make(map[string]string, len(raw))
	for word, value := range raw {
		if len(value) == 0 {
			continue
		}
		var ipa string
		if value[0] == '{' {
			var variants map[string]*string
			if err := json.Unmarshal(value, &variants); err != nil {
				return nil, err
			}
			if def := variants["DEFAULT"]; def != nil {
				ipa = *def
			}
		} else {
			var single *string
			if err := json.Unmarshal(value, &single); err != nil {
				return nil, err
			}
			if single != nil {
				ipa = *single
			}
		}
		if ipa != "" {
			words[word] = ipa
		}
	}
	return words, nil
}

// misakiToARPAbet converts Misaki US IPA symbols into space-separated ARPAbet with lexical stress.
func misakiToARPAbet(ipa string) string {
	runes := []rune(ipa)
	phones := make([]string, 0, len(runes))
	pendingStress := "0"
	emitVowel := func(base string, defaultStress string) {
		stress := pendingStress
		if stress == "0" && defaultStress != "" {
			stress = defaultStress
		}
		phones = append(phones, base+stress)
		pendingStress = "0"
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case 'ˈ':
			pendingStress = "1"
		case 'ˌ':
			pendingStress = "2"
		case ' ', '.', '-', '_':
		case 'ᵊ':
			phones = append(phones, "AH0")
			pendingStress = "0"
		case 'ɜ':
			if i+1 < len(runes) && runes[i+1] == 'ɹ' {
				i++
			}
			emitVowel("ER", "0")
		case 'ə':
			if i+1 < len(runes) && runes[i+1] == 'ɹ' {
				i++
				emitVowel("ER", "0")
			} else {
				emitVowel("AH", "0")
			}
		case 'ɐ':
			emitVowel("AH", "0")
		case 'ɑ':
			emitVowel("AA", "0")
		case 'æ':
			emitVowel("AE", "0")
		case 'ʌ':
			emitVowel("AH", "0")
		case 'ɔ', 'ɒ':
			emitVowel("AO", "0")
		case 'W':
			emitVowel("AW", "0")
		case 'I':
			emitVowel("AY", "0")
		case 'ɛ':
			emitVowel("EH", "0")
		case 'A':
			emitVowel("EY", "0")
		case 'ɪ', 'ᵻ':
			emitVowel("IH", "0")
		case 'i':
			emitVowel("IY", "0")
		case 'O', 'Q':
			emitVowel("OW", "0")
		case 'Y':
			emitVowel("OY", "0")
		case 'ʊ':
			emitVowel("UH", "0")
		case 'u':
			emitVowel("UW", "0")
		case 'a':
			emitVowel("AA", "0")
		case 'b':
			phones = append(phones, "B")
		case 'ʧ':
			phones = append(phones, "CH")
		case 'd':
			phones = append(phones, "D")
		case 'ð':
			phones = append(phones, "DH")
		case 'f':
			phones = append(phones, "F")
		case 'ɡ', 'g':
			phones = append(phones, "G")
		case 'h':
			phones = append(phones, "HH")
		case 'ʤ':
			phones = append(phones, "JH")
		case 'k':
			phones = append(phones, "K")
		case 'l':
			phones = append(phones, "L")
		case 'm':
			phones = append(phones, "M")
		case 'n':
			phones = append(phones, "N")
		case 'ŋ':
			phones = append(phones, "NG")
		case 'p':
			phones = append(phones, "P")
		case 'ɹ', 'r':
			phones = append(phones, "R")
		case 's':
			phones = append(phones, "S")
		case 'ʃ':
			phones = append(phones, "SH")
		case 't', 'ɾ', 'T', 'ʔ':
			phones = append(phones, "T")
		case 'θ':
			phones = append(phones, "TH")
		case 'v':
			phones = append(phones, "V")
		case 'w':
			phones = append(phones, "W")
		case 'j':
			phones = append(phones, "Y")
		case 'z':
			phones = append(phones, "Z")
		case 'ʒ':
			phones = append(phones, "ZH")
		}
	}
	return strings.Join(phones, " ")
}
