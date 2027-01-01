package phonemizer

var portugueseSpelling = &syllableSpelling{
	consonants: map[string][]string{
		"p": {"p"}, "b": {"b"}, "t": {"t"}, "d": {"d"}, "k": {"k", "c"}, "ɡ": {"g"}, "ʧ": {"tS", "ch", "tch", "t"}, "ʤ": {"dZ", "dj", "d"},
		"f": {"f"}, "v": {"v"}, "s": {"s"}, "z": {"z"}, "ʃ": {"S", "sh", "x"}, "ʒ": {"Z", "j"}, "x": {"R", "h", "rr"},
		"m": {"m"}, "n": {"n"}, "ɲ": {"J", "nh"}, "l": {"l"}, "ʎ": {"L", "lh"}, "ɾ": {"4", "r"},
		"j": {"y", "j"}, "w": {"w"},
	},
	vowels: map[string][]string{
		"a": {"a"}, "ɐ": {"6", "ah", "a"}, "e": {"e"}, "ɛ": {"E", "eh", "e"}, "i": {"i"}, "o": {"o"}, "ɔ": {"O", "oh", "o"}, "u": {"u"},
		"ɐ\u0303": {"6~", "an", "a~", "a"}, "e\u0303": {"e~", "en", "e"}, "i\u0303": {"i~", "in", "i"}, "o\u0303": {"o~", "on", "o"}, "u\u0303": {"u~", "un", "u"},
		"j": {"i"}, "w": {"u"}, "j\u0303": {"i~", "in", "i"}, "w\u0303": {"u~", "un", "u"},
	},
	joints:       []string{"", " "},
	starts:       []string{"- ", "・ ", "-"},
	endings:      []string{" -", "-"},
	pairs:        true,
	labialNasals: []string{"m", "n"},
}
