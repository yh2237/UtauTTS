package en

import (
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/g2p"
	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func TestLookupEnglishSources(t *testing.T) {
	tests := map[string]struct {
		phones string
		source g2p.Source
	}{
		"google": {"G UW1 G AH0 L", g2p.SourceMisaki},
		"hello":  {"HH AH0 L OW1", g2p.SourceMisaki},
		"world":  {"W ER1 L D", g2p.SourceMisaki},
	}
	for word, want := range tests {
		entry, err := LookupEnglish(word)
		if err != nil {
			t.Fatalf("%s: %v", word, err)
		}
		if entry.Phones != want.phones || entry.Source != want.source {
			t.Errorf("%s = %q (%s), want %q (%s)", word, entry.Phones, entry.Source, want.phones, want.source)
		}
	}
	for _, blocked := range []string{"aaa", "bbc", "cpu", "blvd", "cc", "kkk"} {
		entry, err := LookupEnglish(blocked)
		if err != nil {
			t.Fatalf("%s: %v", blocked, err)
		}
		if entry.Phones != "" {
			t.Errorf("%s should not match lowercase acronym/noise in dictionary, got %q (%s)", blocked, entry.Phones, entry.Source)
		}
	}
}

func TestRepeatedLettersAndCaseSensitiveAcronyms(t *testing.T) {
	tests := map[string]string{
		"aaa":  "AA1",
		"aaaa": "AA1",
		"eee":  "IY1",
		"ooo":  "UW1",
		"mmm":  "AH0 M",
		"hmm":  "HH AH0 M",
		"shh":  "SH",
		"ph":   "P IY1 EY2 CH",
		"PhD":  "P IY1 EY2 CH D IY2",
		"usb":  "Y UW1 EH2 S B IY2",
		"AAA":  "EY1 EY2 EY2",
		"CPU":  "S IY1 P IY2 Y UW2",
	}
	for word, want := range tests {
		reading, err := ResolveInContext(word, "", "")
		if err != nil {
			t.Fatalf("%s: %v", word, err)
		}
		if reading.Phones != want {
			t.Errorf("%s = %q (%s), want %q", word, reading.Phones, reading.Source, want)
		}
	}
}

func TestEnglishNumberWordsAndNormalize(t *testing.T) {
	tests := map[string]string{
		"21":      "twenty one",
		"2024":    "two thousand twenty four",
		"3.50":    "three point five zero",
		"007":     "zero zero seven",
		"1000000": "one million",
	}
	for input, want := range tests {
		if got := EnglishNumber(input); got != want {
			t.Errorf("EnglishNumber(%q) = %q, want %q", input, got, want)
		}
	}
	for input, want := range map[string]string{"3:15": "three fifteen", "3:05": "three oh five", "120": "one hundred twenty", "0.25": "zero point two five", "007": "zero zero seven",
		"09:30": "nine thirty", "09:05": "nine oh five", "00:30": "zero zero thirty",
		"1st": "first", "2nd": "second", "3rd": "third", "4th": "fourth", "12TH": "twelfth", "20th": "twentieth", "21st": "twenty first",
		"100th": "one hundredth", "1,005th": "one thousand fifth", "May 1st.": "May first."} {
		got := strings.Join(strings.Fields(Normalize(input)), " ")
		if got != want {
			t.Errorf("%q: %q want %q", input, got, want)
		}
	}
	got, err := Parse(linguistics.PhonemizerEnglish, "Meet me at 3:15.", "", nil)
	if err != nil || !strings.Contains(got.Reading, "TH R IY1") {
		t.Fatalf("number lost: %q %v", got.Reading, err)
	}
	if words := Words(`"hello" 'world'`); strings.Join(words, " ") != "hello world" {
		t.Fatalf("quoted words = %q", words)
	}
}

func TestEnglishAbbreviationPeriodsAreNotPauses(t *testing.T) {
	for text, want := range map[string]string{
		"I met Mr. Smith.":                                          "I met Mr Smith <pause>",
		"Meet at 9:00 a.m. on Main St. or 5pm.":                     "Meet at nine a.m on Main Street or five p.m <pause>",
		"It opened at 9 a.m. John left.":                            "It opened at nine a.m <pause> John left <pause>",
		"The U.S. Army left St. Louis.":                             "The U.S Army left Saint Louis <pause>",
		"He left the U.S. He likes J. Smith, not plan B. John did.": "He left the U.S <pause> He likes J Smith <pause> not plan B <pause> John did <pause>",
		"No. 5 took pens, etc. to class. No. It is I. He did.":      "number five took pens <pause> etc to class <pause> No <pause> It is I <pause> He did <pause>",
		"Mr.Smith met J.K.Rowling in St.Louis.":                     "Mr Smith met J.K Rowling in Saint Louis <pause>",
		"Ask Dr.Brown.":                                             "Ask Dr Brown <pause>",
		"Open a.co.jp.":                                             "Open a <pause> co <pause> jp <pause>",
	} {
		if got := strings.Join(Words(text), " "); got != want {
			t.Errorf("Words(%q) = %q, want %q", text, got, want)
		}
	}
	for word, want := range map[string]string{"U.S": "Y UW1 EH2 S", "U.N's": "Y UW1 EH2 N Z"} {
		if reading, err := ResolveInContext(word, "", ""); err != nil || reading.Phones != want {
			t.Errorf("%s = %q, %v, want %q", word, reading.Phones, err, want)
		}
	}
}

func TestEnglishReadUsesUnambiguousVerbContext(t *testing.T) {
	for _, tc := range []struct{ text, reading string }{
		{"Please read this text aloud.", "R IY1 D"},
		{"Read this book.", "R IY1 D"},
		{"I have read this book.", "R EH1 D"},
		{"I read it yesterday.", "R EH1 D"},
	} {
		got, err := Parse(linguistics.PhonemizerEnglishDelta, tc.text, "", nil)
		if err != nil || !strings.Contains(got.Reading, tc.reading) {
			t.Fatalf("%q = %q, %v", tc.text, got.Reading, err)
		}
	}
	got, err := Parse(linguistics.PhonemizerEnglishVCCV, "Please read this.", "", map[string]string{"read": "R EH1 D"})
	if err != nil || !strings.Contains(got.Reading, "R EH1 D") {
		t.Fatalf("dictionary override lost: %q, %v", got.Reading, err)
	}
}

func TestEnglishOOVAcrossPhonemizersAndDictionaryOverride(t *testing.T) {
	for _, phonemizer := range []string{
		linguistics.PhonemizerEnglish,
		linguistics.PhonemizerEnglishDelta,
		linguistics.PhonemizerEnglishVCCV,
		linguistics.PhonemizerEnglishCV,
	} {
		got, err := Parse(phonemizer, "phlame", "", nil)
		if err != nil || got.Reading != "F L EY M" || len(got.Morae) == 0 {
			t.Fatalf("%s: %q %v", phonemizer, got.Reading, err)
		}
		for _, unit := range got.Morae {
			if unit.StressKnown {
				t.Fatalf("unknown word gained stress: %+v", unit)
			}
		}
		override, err := Parse(phonemizer, "phlame", "", map[string]string{"phlame": "F L AE1 M"})
		if err != nil || override.Reading != "F L AE1 M" {
			t.Fatalf("%s override: %q %v", phonemizer, override.Reading, err)
		}
		if hushed, err := Parse(phonemizer, "shh", "", nil); err != nil || len(hushed.Morae) == 0 {
			t.Fatalf("%s vowelless word: %+v %v", phonemizer, hushed.Morae, err)
		}
		explicit, err := Parse(phonemizer, "phlame", "F L IY1 M", nil)
		if err != nil || explicit.Reading != "F L IY1 M" {
			t.Fatalf("%s explicit reading: %q %v", phonemizer, explicit.Reading, err)
		}
	}
}

func TestEnglishPhoneCodasAndTiming(t *testing.T) {
	for _, phonemizer := range []string{linguistics.PhonemizerEnglish, linguistics.PhonemizerEnglishCV} {
		got, err := Parse(phonemizer, "", "T EH1 S T | R IY1 D | SP", nil)
		if err != nil {
			t.Fatal(err)
		}
		for i, role := range []string{"onset", "nucleus", "coda", "coda", "onset", "nucleus", "coda"} {
			if got.Morae[i].Phones[0].Role != role {
				t.Fatalf("%s phone %d: got %s, want %s", phonemizer, i, got.Morae[i].Phones[0].Role, role)
			}
		}
	}
	got, err := Parse(linguistics.PhonemizerEnglish, "", "S T AE1", nil)
	if err != nil || got.Morae[0].DurationScale <= got.Morae[1].DurationScale {
		t.Fatalf("%+v %v", got.Morae, err)
	}
	if _, err := Parse(linguistics.PhonemizerEnglish, "", "K INVALID AE1", nil); err == nil {
		t.Fatal("invalid phone accepted")
	}
	if _, err := Parse(linguistics.PhonemizerEnglishCV, "", "K INVALID AE1", nil); err == nil {
		t.Fatal("invalid phone accepted for cv")
	}
}

func TestEnglishLexicalStressAndSyllables(t *testing.T) {
	for _, phone := range []struct {
		vowel, symbol string
		stress        int
		stressKnown   bool
	}{
		{"AH0", "ah", 0, true}, {"AH1", "ah", 1, true}, {"AH2", "ah", 2, true},
		{"AH", "ah", 0, false}, {"AX", "ax", 0, false},
	} {
		got, err := Parse(linguistics.PhonemizerEnglishDelta, "", "HH "+phone.vowel+" N | SP", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Reading != "HH "+phone.vowel+" N | SP" || len(got.Morae) != 2 || !got.Morae[1].Pause {
			t.Fatalf("%s: reading=%q morae=%+v", phone.vowel, got.Reading, got.Morae)
		}
		m := got.Morae[0]
		if m.Vowel != phone.symbol || m.Phones[1].Symbol != phone.symbol || m.Stress != phone.stress || m.StressKnown != phone.stressKnown {
			t.Fatalf("lexical stress/phone metadata changed: %s %+v", phone.vowel, m)
		}
	}
}
