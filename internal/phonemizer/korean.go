package phonemizer

var koreanSpelling = &syllableSpelling{
	consonants: map[string][]string{
		"k": {"g"}, "ɡ": {"g"}, "k\u0348": {"gg", "kk", "k"}, "kʰ": {"k"},
		"t": {"d"}, "d": {"d"}, "t\u0348": {"dd", "tt", "t"}, "tʰ": {"t"},
		"p": {"b"}, "b": {"b"}, "p\u0348": {"bb", "pp", "p"}, "pʰ": {"p"},
		"tɕ": {"j", "d"}, "dʑ": {"j", "d"}, "tɕ\u0348": {"jj", "t"}, "tɕʰ": {"ch", "t"},
		"s": {"s"}, "ɕ": {"s", "sh"}, "s\u0348": {"ss", "s"}, "ɕ\u0348": {"ss", "s"}, "h": {"h"}, "ç": {"h"},
		"m": {"m"}, "n": {"n"}, "ŋ": {"ng"}, "l": {"l"}, "ɾ": {"r"},
		"k\u031a": {"K", "k"}, "t\u031a": {"T", "t"}, "p\u031a": {"P", "p"},
		"j": {"y"}, "w": {"w"}, "ɰ": {"eu"},
	},
	vowels: map[string][]string{"a": {"a"}, "e": {"e", "ae"}, "ʌ": {"eo"}, "o": {"o"}, "ɯ": {"eu"}, "u": {"u"}, "i": {"i"}},
	prevocalic: map[string][]string{
		"k\u0348": {"gg", "kk", "g"}, "t\u0348": {"dd", "tt", "d"}, "p\u0348": {"bb", "pp", "b"},
		"tɕ": {"j"}, "dʑ": {"j"}, "tɕ\u0348": {"jj", "j"}, "tɕʰ": {"ch"},
		"ɕ": {"s", "sh"}, "s\u0348": {"ss", "s"}, "ɕ\u0348": {"ss", "s"}, "l": {"l", "r"}, "ɰ": {"eu", "u", ""},
	},
	joints:  []string{""},
	starts:  []string{"- ", "-"},
	endings: []string{" R", " -", "-"},
	pairs:   true,
}
