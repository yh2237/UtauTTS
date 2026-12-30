package en

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed lexicon/us_gold.json.gz
var misakiGoldDictionary []byte

var misakiGoldText = sortedText{gzipped: misakiGoldDictionary, key: func(line []byte) []byte {
	line, found := bytes.CutPrefix(line, []byte(`  "`))
	if !found {
		return nil
	}
	word, _, _ := bytes.Cut(line, []byte{'"'})
	return word
}}

// Standalone function-word defaults matching natural General American speech.
var misakiFunctionDefaults = map[string]string{
	"a":   "AH0",
	"an":  "AH0 N",
	"the": "DH AH0",
	"to":  "T UW0",
	"i":   "AY1",
}

func lookupMisakiGold(word string) (string, error) {
	lower := strings.ToLower(word)
	if phones, ok := misakiFunctionDefaults[lower]; ok && word != "A" {
		return phones, nil
	}
	for _, key := range []string{word, lower} {
		ipa, err := lookupMisakiIPA(key)
		if err != nil {
			return "", err
		}
		if phones := misakiToARPAbet(ipa); phones != "" {
			return phones, nil
		}
	}
	return "", nil
}

func lookupMisakiIPA(word string) (string, error) {
	text, err := misakiGoldText.find(word)
	if err != nil || text == nil {
		return "", err
	}
	_, text, _ = bytes.Cut(text, []byte(`": `))
	var value json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(text)).Decode(&value); err != nil {
		return "", err
	}
	if value[0] == '{' {
		var variants map[string]string
		err := json.Unmarshal(value, &variants)
		return variants["DEFAULT"], err
	}
	var ipa string
	return ipa, json.Unmarshal(value, &ipa)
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
