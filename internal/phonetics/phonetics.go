package phonetics

import (
	"math"
	"strings"
)

const nasalization = "\u0303"

type vowel struct {
	f1, f2 float64
	rhotic bool
}

var vowels = map[string]vowel{
	"i": {f1: 280, f2: 2250}, "y": {f1: 270, f2: 1850}, "ɪ": {f1: 400, f2: 1950}, "e": {f1: 420, f2: 2100}, "ɛ": {f1: 560, f2: 1850},
	"æ": {f1: 690, f2: 1700}, "a": {f1: 750, f2: 1300}, "ɑ": {f1: 730, f2: 1100}, "ɐ": {f1: 640, f2: 1400}, "ʌ": {f1: 630, f2: 1220},
	"e̞": {f1: 490, f2: 1950}, "o̞": {f1: 490, f2: 880},
	"ɪ̯": {f1: 330, f2: 2100}, "ʊ̯": {f1: 340, f2: 850},
	"ɘ": {f1: 480, f2: 1650},
	"ə": {f1: 520, f2: 1400}, "ɝ": {f1: 480, f2: 1350, rhotic: true}, "ɚ": {f1: 480, f2: 1350, rhotic: true}, "ɨ": {f1: 360, f2: 1450}, "ʅ": {f1: 370, f2: 1650, rhotic: true},
	"ɯ": {f1: 320, f2: 1300}, "u": {f1: 300, f2: 800}, "ʊ": {f1: 430, f2: 1050}, "o": {f1: 440, f2: 850},
	"ɔ": {f1: 580, f2: 880}, "ɤ": {f1: 460, f2: 1100}, "ø": {f1: 400, f2: 1600}, "œ": {f1: 550, f2: 1500},
}

var glides = map[string]string{"j": "i", "w": "u", "ɥ": "y"}

type manner int

const (
	stop manner = iota
	affricate
	fricative
	nasal
	lateral
	tap
	trill
	approximant
)

type consonant struct {
	place  float64
	manner manner
	voiced bool
}

var consonants = map[string]consonant{
	"p": {0, stop, false}, "b": {0, stop, true}, "b̥": {0, stop, true}, "t": {2.3, stop, false}, "d": {2.3, stop, true}, "d̥": {2.3, stop, true},
	"k": {5.5, stop, false}, "ɡ": {5.5, stop, true}, "ɡ̊": {5.5, stop, true}, "ʔ": {7, stop, false},
	"ts": {2.3, affricate, false}, "dz": {2.3, affricate, true}, "tʃ": {3.3, affricate, false}, "dʒ": {3.3, affricate, true},
	"tʂ": {3.3, affricate, false}, "dʐ": {3.3, affricate, true}, "tɕ": {3.7, affricate, false}, "dʑ": {3.7, affricate, true},
	"ɸ": {0, fricative, false}, "f": {.6, fricative, false}, "v": {.6, fricative, true}, "β": {0, fricative, true}, "θ": {2, fricative, false}, "ð": {2, fricative, true},
	"s": {2.3, fricative, false}, "z": {2.3, fricative, true}, "ʃ": {3.3, fricative, false}, "ʒ": {3.3, fricative, true}, "ʂ": {3.3, fricative, false}, "ɕ": {3.7, fricative, false},
	"ç": {4.2, fricative, false}, "ʝ": {4.2, fricative, true}, "x": {5.5, fricative, false}, "ɣ": {5.5, fricative, true}, "ʁ": {6, fricative, true}, "h": {7, fricative, false},
	"m": {0, nasal, true}, "n": {2.3, nasal, true}, "ɲ": {4.2, nasal, true}, "ŋ": {5.5, nasal, true}, "ɴ": {5.5, nasal, true},
	"l": {2.3, lateral, true}, "ɫ": {2.3, lateral, true}, "ʎ": {4.2, lateral, true},
	"ɾ": {2.3, tap, true}, "r": {2.3, trill, true}, "ɹ": {2.6, approximant, true}, "ɻ": {3, approximant, true},
	"j": {4.2, approximant, true}, "w": {3, approximant, true}, "ɥ": {4, approximant, true},
}

var mannerDistance = map[[2]manner]float64{
	{stop, affricate}: .35, {stop, fricative}: .5, {stop, nasal}: .5, {stop, lateral}: .6, {stop, tap}: .45, {stop, trill}: .6, {stop, approximant}: .7,
	{affricate, fricative}: .3, {affricate, nasal}: .7, {affricate, lateral}: .7, {affricate, tap}: .6, {affricate, trill}: .6, {affricate, approximant}: .7,
	{fricative, nasal}: .7, {fricative, lateral}: .6, {fricative, tap}: .5, {fricative, trill}: .5, {fricative, approximant}: .5,
	{nasal, lateral}: .35, {nasal, tap}: .45, {nasal, trill}: .5, {nasal, approximant}: .5,
	{lateral, tap}: .2, {lateral, trill}: .35, {lateral, approximant}: .35, {tap, trill}: .1, {tap, approximant}: .4, {trill, approximant}: .4,
}

var perceived = map[[2]string]float64{
	{"b", "b̥"}: .08, {"d", "d̥"}: .08, {"ɡ", "ɡ̊"}: .08, {"p", "b̥"}: .2, {"t", "d̥"}: .2, {"k", "ɡ̊"}: .2,
	{"v", "b"}: .25, {"v", "b̥"}: .45, {"v", "w"}: .3, {"v", "β"}: .08, {"v", "f"}: .28, {"β", "b"}: .08, {"β", "b̥"}: .15, {"ɣ", "ɡ"}: .08, {"ɣ", "ɡ̊"}: .15,
	{"ð", "d"}: .2, {"ð", "d̥"}: .25, {"f", "h"}: .4, {"f", "x"}: .4, {"x", "h"}: .08, {"x", "ç"}: .15, {"ɸ", "h"}: .3, {"ʁ", "h"}: .15, {"ʁ", "x"}: .12,
	{"ɯ", "u"}: .1, {"ɯ", "ʊ"}: .12, {"u", "ʊ"}: .1, {"o", "ʊ"}: .22, {"o̞", "ʊ"}: .22, {"ɤ", "ʊ"}: .12, {"y", "ɪ̯"}: .3, {"y", "ɯ"}: .1, {"ɥ", "ɯ"}: .12, {"ɥ", "j"}: .3, {"ɯ", "ʊ̯"}: .1, {"ə", "a"}: .2, {"ɯ", "ɝ"}: .2, {"ɯ", "ɚ"}: .2, {"ɤ", "o"}: .25, {"ɤ", "o̞"}: .2, {"ʅ", "i"}: .2, {"ɤ", "ɔ"}: .25,
	{"ts", "s"}: .25, {"dz", "z"}: .08, {"dʒ", "ʒ"}: .1, {"dʑ", "ʒ"}: .12, {"dʐ", "ʒ"}: .12,
	{"ɹ", "ɻ"}: .04, {"ɹ", "w"}: .35, {"ɹ", "ɾ"}: .25, {"ɹ", "r"}: .3, {"ɹ", "l"}: .4, {"ɻ", "ʒ"}: .28, {"ɻ", "w"}: .35, {"ɻ", "ɾ"}: .25, {"ɻ", "r"}: .35,
	{"ʝ", "j"}: .12, {"ʝ", "dʒ"}: .2, {"ʝ", "dʑ"}: .35, {"ʝ", "ʒ"}: .15, {"ʎ", "j"}: .25, {"ʎ", "l"}: .25,
	{"ɴ", "n"}: .1, {"ɴ", "m"}: .1, {"ɴ", "ŋ"}: .04, {"ɫ", "l"}: .05, {"ɫ", "w"}: .3, {"ɚ", "ɾ"}: .25, {"ɚ", "r"}: .3, {"ɹ", "ɚ"}: .1, {"ɚ", "ɝ"}: .05, {"ɻ", "ɚ"}: .12, {"ɹ", "ɝ"}: .12, {"ɻ", "ɝ"}: .12,
	{"ɫ", "u"}: .25, {"ɫ", "ʊ"}: .22, {"ɫ", "o"}: .22, {"ɫ", "ɯ"}: .3, {"ɫ", "ɔ"}: .25, {"ɹ", "j"}: .6, {"ɻ", "j"}: .55, {"l", "j"}: .6, {"ɾ", "j"}: .6, {"l", "w"}: .45, {"ɾ", "w"}: .5, {"r", "w"}: .5, {"r", "j"}: .6, {"ɚ", "ə"}: .3, {"ɝ", "ə"}: .3, {"ŋ", "n"}: .12, {"ŋ", "ɲ"}: .3, {"ŋ", "m"}: .3,
}

const (
	vowelBark    = .18
	placeUnit    = .12
	voicingPart  = .25
	contrastPart = .15
	glidePart    = .08
	unrelatedMax = 1.0
)

func IsVowel(sound string) bool {
	_, ok := vowels[strings.TrimSuffix(sound, nasalization)]
	return ok
}

func IsGlide(sound string) bool { return glides[sound] != "" }

func IsNasalVowel(sound string) bool { return IsVowel(sound) && strings.HasSuffix(sound, nasalization) }

func IsNasal(sound string) bool { return consonants[sound].manner == nasal && consonants[sound].voiced }

func HasBurst(sound string) bool {
	c, ok := consonants[sound]
	return ok && (c.manner == stop || c.manner == affricate)
}

func Known(sound string) bool {
	_, ok := consonants[sound]
	return ok || IsVowel(sound)
}

func Distance(a, b string) float64 {
	if a == b {
		return 0
	}
	if value, ok := perceived[[2]string{a, b}]; ok {
		return value
	}
	if value, ok := perceived[[2]string{b, a}]; ok {
		return value
	}
	va, vb := IsVowel(a), IsVowel(b)
	if !va && !vb && glides[a] != "" && glides[b] != "" {
		return min(unrelatedMax, vowelDistance(glides[a], glides[b]))
	}
	if !va && !vb {
		return consonantDistance(consonants[a], consonants[b])
	}
	extra := 0.0
	if !va {
		if a = glides[a]; a == "" {
			return unrelatedMax
		}
		extra = glidePart
	}
	if !vb {
		if b = glides[b]; b == "" {
			return unrelatedMax
		}
		extra = glidePart
	}
	return min(unrelatedMax, vowelDistance(a, b)+extra)
}

func vowelDistance(a, b string) float64 {
	left, right := vowels[strings.TrimSuffix(a, nasalization)], vowels[strings.TrimSuffix(b, nasalization)]
	distance := vowelBark * math.Hypot(bark(left.f1)-bark(right.f1), .6*(bark(left.f2)-bark(right.f2)))
	if left.rhotic != right.rhotic {
		distance += .12
	}
	if strings.HasSuffix(a, nasalization) != strings.HasSuffix(b, nasalization) {
		distance += .12
	}
	return distance
}

func bark(hz float64) float64 { return 26.81*hz/(1960+hz) - .53 }

func consonantDistance(a, b consonant) float64 {
	place := math.Abs(a.place - b.place)
	distance := min(.6, placeUnit*place)
	if a.manner == b.manner && place > .9 {
		distance += contrastPart
	}
	if a.manner != b.manner {
		if value, ok := mannerDistance[[2]manner{a.manner, b.manner}]; ok {
			distance += value
		} else {
			distance += mannerDistance[[2]manner{b.manner, a.manner}]
		}
	}
	if a.voiced != b.voiced {
		distance += voicingPart
	}
	return min(unrelatedMax, distance)
}
