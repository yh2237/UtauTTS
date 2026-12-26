package phonemizer

var spanishSpelling = &syllableSpelling{
	consonants: map[string][]string{
		"p": {"p"}, "t": {"t"}, "k": {"k", "c"}, "b": {"b", "v"}, "β": {"b", "v"}, "d": {"d"}, "ð": {"d"}, "ɡ": {"g"}, "ɣ": {"g"},
		"f": {"f"}, "θ": {"z", "s"}, "s": {"s"}, "x": {"j", "h", "x"}, "ʧ": {"ch"}, "ʝ": {"y", "ll"}, "ʎ": {"ll", "y"},
		"m": {"m"}, "n": {"n"}, "ŋ": {"n", "ng"}, "ɲ": {"nn", "ñ", "nh", "ny", "n"}, "l": {"l"}, "ɾ": {"4", "r"}, "r": {"rr", "r"},
		"w": {"w", "u"}, "j": {"y", "i"},
	},
	vowels: map[string][]string{"a": {"a"}, "e": {"e"}, "i": {"i"}, "o": {"o"}, "u": {"u"}, "j": {"i"}, "w": {"u"}},
	front: map[string][]string{
		"k": {"k", "qu"}, "ɡ": {"gu", "g"}, "ɣ": {"gu", "g"}, "θ": {"z", "c", "s"},
	},
	prevocalic: map[string][]string{"r": {"rr", "R", "r"}},
	clusters:   map[string][]string{"ps": {"ps"}, "bs": {"ps", "bs"}, "βs": {"ps", "bs"}, "ðs": {"ds"}, "ds": {"ds"}, "ts": {"ds", "ts"}, "ɣs": {"ks"}},
	joints:     []string{""},
	starts:     []string{"- ", "-"},
	endings:    []string{" -", "-", " R"},
}

func spanishVowel(symbol string) string {
	if names := spanishSpelling.vowels[symbol]; names != nil {
		return names[0]
	}
	return ""
}
