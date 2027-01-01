package ko

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func symbols(text string) map[rune]string {
	result := map[rune]string{}
	fields := strings.Fields(text)
	for i := 0; i+1 < len(fields); i += 2 {
		result[[]rune(fields[i])[0]] = fields[i+1]
	}
	return result
}

var (
	onsetSymbols = symbols("ㄱ k ㄲ k͈ ㅋ kʰ ㄷ t ㄸ t͈ ㅌ tʰ ㅂ p ㅃ p͈ ㅍ pʰ ㅈ tɕ ㅉ tɕ͈ ㅊ tɕʰ ㅅ s ㅆ s͈ ㅎ h ㄴ n ㄹ ɾ ㅁ m")
	codaSymbols  = symbols("ㄱ k̚ ㄷ t̚ ㅂ p̚ ㄴ n ㅁ m ㅇ ŋ ㄹ l")
	voiced       = map[string]string{"k": "ɡ", "t": "d", "p": "b", "tɕ": "dʑ"}
	palatal      = map[string]string{"s": "ɕ", "s͈": "ɕ͈", "h": "ç"}

	vowelSymbols = symbols("ㅏ a ㅐ e ㅑ ja ㅒ je ㅓ ʌ ㅔ e ㅕ jʌ ㅖ je ㅗ o ㅘ wa ㅙ we ㅚ we ㅛ jo ㅜ u ㅝ wʌ ㅞ we ㅟ wi ㅠ ju ㅡ ɯ ㅢ ɰi ㅣ i")
)

const sonorantCodas = "ㄴㄹㅁㅇ"

var (
	leans = words(`거 거다 거야 거예요 거죠 거조 걷 걷또 걷뜰 걷뜨리 걷뜨를 걷처럼 걷꽈 걷뽀다 거시 거시다 거시고 거시라고 거시라는 거시얻따 거시조 거심니다 거슨 거슬 거세 거스로 건 걸 걸로 게 검니다
곧또 고시 고슨 고슬 고세 고세서 고스로 데 데다 데서 데는 데도 등 등은 등을 등이 등의 등에 등으로 등도 뒤 번 번째 번도 배 개 개가 개를 개에 개로 간 가네 달 다레 대 대로 동안 바 바에 중 중에 중에서 중이다 중인
저기 적또 정도 정도로 점 저미 저믄 저믈 점도 지 줄 가지 가튼 경우 경우가 경우는 경우도 경우에는 대한 대해 관해 걸처 드러 들면 저네 보고 보면 보니 보는 볼까 봐 주는 주기 준 줌니다`)
	leaningVerbs = strings.Fields("되 된 될 됨 돼 됃 받 바드 바다")
	leaders      = words("한 두 세 네 안 모든 어떤 어느 이런 그런 다른 더욱 훨씬")
)

func sameAccentualPhrase(previous, word string) bool {
	return leaders[previous] || leans[word] || startsWithAny(word, leaningVerbs)
}

func addPhones(morae []linguistics.Mora, syllables []syllable) {
	linked := make([]bool, len(syllables))
	for i := 0; i+1 < len(syllables); i++ {
		a, b := &syllables[i], &syllables[i+1]
		if a.vowel == 0 || b.vowel == 0 {
			continue
		}
		a.coda = closed[a.coda]
		switch {
		case b.onset == 'ㅇ':
			if a.coda != 'ㅇ' && a.coda != 0 {
				b.onset, a.coda, linked[i+1] = a.coda, 0, true
			}
		case b.onset == 'ㅎ' && aspirated[a.coda] != 0:
			b.onset, a.coda = aspirated[a.coda], 0
		}
	}
	for i, s := range syllables {
		if s.vowel == 0 {
			continue
		}
		mora := &morae[i]
		add := func(symbol, role string) {
			mora.Phones = append(mora.Phones, linguistics.Phone{Symbol: symbol, Role: role})
		}
		glide, vowel := "", []rune(vowelSymbols[s.vowel])
		if len(vowel) > 1 {
			glide, vowel = string(vowel[0]), vowel[1:]
		}
		if symbol := onsetSymbols[s.onset]; symbol != "" {
			previous := syllable{}
			if i > 0 {
				previous = syllables[i-1]
			}
			if previous.vowel != 0 && (previous.coda == 0 || strings.ContainsRune(sonorantCodas, previous.coda)) && voiced[symbol] != "" &&
				(linked[i] || !startsWord(morae, i) || sameAccentualPhrase(wordAt(morae, i-1), wordAt(morae, i))) {
				symbol = voiced[symbol]
			}
			if (glide == "j" || string(vowel) == "i") && glide != "ɰ" && palatal[symbol] != "" {
				symbol = palatal[symbol]
			}
			if s.onset == 'ㄹ' && previous.coda == 'ㄹ' {
				symbol = "l"
			}
			add(symbol, "onset")
		}
		if glide != "" {
			add(glide, "onset")
		}
		add(string(vowel), "nucleus")
		if symbol := codaSymbols[s.coda]; symbol != "" {
			add(symbol, "coda")
		}
		for _, phone := range mora.Phones {
			switch phone.Role {
			case "onset":
				mora.Consonant += phone.Symbol
			default:
				mora.Vowel += phone.Symbol
			}
		}
	}
}

func startsWord(morae []linguistics.Mora, i int) bool {
	return i == 0 || morae[i-1].WordIndex != morae[i].WordIndex
}

func wordAt(morae []linguistics.Mora, i int) string {
	first, last := i, i
	for !startsWord(morae, first) {
		first--
	}
	for !morae[last].WordEnd {
		last++
	}
	var word strings.Builder
	for _, mora := range morae[first : last+1] {
		word.WriteString(mora.Text)
	}
	return word.String()
}
