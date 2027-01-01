package phonetics

import (
	"math"
	"strings"
)

const (
	nasalization = "\u0303"
	aspiration   = "ʰ"
	tenseness    = "\u0348"
	unreleased   = "\u031a"
	secondary    = "ʲ" + nasalization + aspiration + tenseness + unreleased
)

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

type Manner int

const (
	NotConsonant Manner = iota
	Stop
	Affricate
	Fricative
	Nasal
	Lateral
	Tap
	Trill
	Approximant
)

type consonant struct {
	place  float64
	manner Manner
	voiced bool
}

var consonants = map[string]consonant{
	"p": {0, Stop, false}, "b": {0, Stop, true}, "b̥": {0, Stop, true}, "t": {2.3, Stop, false}, "d": {2.3, Stop, true}, "d̥": {2.3, Stop, true},
	"k": {5.5, Stop, false}, "ɡ": {5.5, Stop, true}, "ɡ̊": {5.5, Stop, true}, "ʔ": {7, Stop, false},
	"ts": {2.3, Affricate, false}, "dz": {2.3, Affricate, true}, "tʃ": {3.3, Affricate, false}, "dʒ": {3.3, Affricate, true},
	"tʂ": {3.3, Affricate, false}, "dʐ": {3.3, Affricate, true}, "tɕ": {3.7, Affricate, false}, "dʑ": {3.7, Affricate, true},
	"ɸ": {0, Fricative, false}, "f": {.6, Fricative, false}, "v": {.6, Fricative, true}, "β": {0, Fricative, true}, "θ": {2, Fricative, false}, "ð": {2, Fricative, true},
	"s": {2.3, Fricative, false}, "z": {2.3, Fricative, true}, "ʃ": {3.3, Fricative, false}, "ʒ": {3.3, Fricative, true}, "ʂ": {3.3, Fricative, false}, "ɕ": {3.7, Fricative, false},
	"ç": {4.2, Fricative, false}, "ʝ": {4.2, Fricative, true}, "x": {5.5, Fricative, false}, "ɣ": {5.5, Fricative, true}, "ʁ": {6, Fricative, true}, "h": {7, Fricative, false},
	"m": {0, Nasal, true}, "n": {2.3, Nasal, true}, "ɲ": {4.2, Nasal, true}, "ŋ": {5.5, Nasal, true}, "ɴ": {5.5, Nasal, true},
	"l": {2.3, Lateral, true}, "ɫ": {2.3, Lateral, true}, "ʎ": {4.2, Lateral, true},
	"ɾ": {2.3, Tap, true}, "r": {2.3, Trill, true}, "ɹ": {2.6, Approximant, true}, "ɻ": {3, Approximant, true},
	"β̞": {0, Approximant, true}, "ð̞": {2, Approximant, true}, "ɣ̞": {5.5, Approximant, true}, "ʝ̞": {4.2, Approximant, true},
	"j": {4.2, Approximant, true}, "w": {3, Approximant, true}, "ɥ": {4, Approximant, true}, "ɰ": {5.5, Approximant, true},
}

var mannerDistance = map[[2]Manner]float64{
	{Stop, Affricate}: .35, {Stop, Fricative}: .5, {Stop, Nasal}: .5, {Stop, Lateral}: .6, {Stop, Tap}: .45, {Stop, Trill}: .6, {Stop, Approximant}: .7,
	{Affricate, Fricative}: .3, {Affricate, Nasal}: .7, {Affricate, Lateral}: .7, {Affricate, Tap}: .6, {Affricate, Trill}: .6, {Affricate, Approximant}: .7,
	{Fricative, Nasal}: .7, {Fricative, Lateral}: .6, {Fricative, Tap}: .5, {Fricative, Trill}: .5, {Fricative, Approximant}: .5,
	{Nasal, Lateral}: .35, {Nasal, Tap}: .45, {Nasal, Trill}: .5, {Nasal, Approximant}: .5,
	{Lateral, Tap}: .2, {Lateral, Trill}: .35, {Lateral, Approximant}: .35, {Tap, Trill}: .1, {Tap, Approximant}: .4, {Trill, Approximant}: .4,
}

var perceived = map[[2]string]float64{
	{"b", "b̥"}: .08, {"d", "d̥"}: .08, {"ɡ", "ɡ̊"}: .08, {"p", "b̥"}: .2, {"t", "d̥"}: .2, {"k", "ɡ̊"}: .2,
	{"p\u0348", "b̥"}: .1, {"t\u0348", "d̥"}: .1, {"k\u0348", "ɡ̊"}: .1,
	{"v", "b"}: .25, {"v", "b̥"}: .45, {"v", "w"}: .3, {"v", "β"}: .08, {"v", "f"}: .28, {"β", "b"}: .08, {"β", "b̥"}: .15, {"ɣ", "ɡ"}: .08, {"ɣ", "ɡ̊"}: .15,
	{"ð", "d"}: .2, {"ð", "d̥"}: .25, {"f", "h"}: .4, {"f", "x"}: .4, {"x", "h"}: .08, {"x", "ç"}: .15, {"ɸ", "h"}: .3, {"ʁ", "h"}: .15, {"ʁ", "x"}: .12,
	{"ɯ", "u"}: .1, {"ɯ", "ʊ"}: .12, {"u", "ʊ"}: .1, {"o", "ʊ"}: .22, {"o̞", "ʊ"}: .22, {"ɤ", "ʊ"}: .12, {"y", "ɪ̯"}: .3, {"y", "ɯ"}: .1, {"ɥ", "ɯ"}: .12, {"ɥ", "j"}: .3, {"ɯ", "ʊ̯"}: .1, {"ə", "a"}: .2, {"ɯ", "ɝ"}: .2, {"ɯ", "ɚ"}: .2, {"ɤ", "o"}: .25, {"ɤ", "o̞"}: .2, {"ʅ", "i"}: .2, {"ɤ", "ɔ"}: .25,
	{"ts", "s"}: .25, {"dz", "z"}: .08, {"dʒ", "ʒ"}: .1, {"dʑ", "ʒ"}: .12, {"dʐ", "ʒ"}: .12,
	{"ɹ", "ɻ"}: .04, {"ɹ", "w"}: .35, {"ɹ", "ɾ"}: .25, {"ɹ", "r"}: .3, {"ɹ", "l"}: .4, {"ɻ", "ʒ"}: .28, {"ɻ", "w"}: .35, {"ɻ", "ɾ"}: .25, {"ɻ", "r"}: .35,
	{"ʝ", "j"}: .12, {"ʝ", "dʒ"}: .2, {"ʝ", "dʑ"}: .35, {"ʝ", "ʒ"}: .15, {"ʎ", "j"}: .25, {"ʎ", "l"}: .25,
	{"ɴ", "n"}: .1, {"ɴ", "m"}: .1, {"ɴ", "ŋ"}: .04, {"ɫ", "l"}: .05, {"ɫ", "w"}: .3, {"ɚ", "ɾ"}: .25, {"ɚ", "r"}: .3, {"ɹ", "ɚ"}: .1, {"ɚ", "ɝ"}: .05, {"ɻ", "ɚ"}: .12, {"ɹ", "ɝ"}: .12, {"ɻ", "ɝ"}: .12,
	{"ɫ", "u"}: .25, {"ɫ", "ʊ"}: .22, {"ɫ", "o"}: .22, {"ɫ", "ɯ"}: .3, {"ɫ", "ɔ"}: .25, {"ɹ", "j"}: .6, {"ɻ", "j"}: .55, {"l", "j"}: .6, {"ɾ", "j"}: .6, {"l", "w"}: .45, {"ɾ", "w"}: .5, {"r", "w"}: .5, {"r", "j"}: .6, {"ɚ", "ə"}: .3, {"ɝ", "ə"}: .3, {"ŋ", "n"}: .12, {"ŋ", "ɲ"}: .3, {"ŋ", "m"}: .3,
}

var phonations = map[[2]string]float64{
	{"", aspiration}: .05, {"", tenseness}: .1, {"", unreleased}: .05, {aspiration, tenseness}: .2, {aspiration, unreleased}: .1, {tenseness, unreleased}: .1,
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

func consonantOf(sound string) consonant {
	if c, ok := consonants[sound]; ok {
		return c
	}
	return consonants[strings.TrimRight(sound, secondary)]
}

func MannerOf(sound string) Manner { return consonantOf(sound).manner }

func IsNasal(sound string) bool { return MannerOf(sound) == Nasal }

func IsVoiced(sound string) bool { return consonantOf(sound).voiced }

func HasBurst(sound string) bool {
	manner := MannerOf(sound)
	return manner == Stop || manner == Affricate
}

func IsObstruent(sound string) bool { return HasBurst(sound) || MannerOf(sound) == Fricative }

func IsSonorant(sound string) bool { return MannerOf(sound) >= Nasal }

func Known(sound string) bool {
	sound, _ = cutPhonation(sound)
	_, ok := consonants[sound]
	return ok || IsVowel(sound)
}

func IsUnreleased(sound string) bool { return strings.HasSuffix(sound, unreleased) }

func cutPhonation(sound string) (base, phonation string) {
	for _, mark := range []string{aspiration, tenseness, unreleased} {
		if base, ok := strings.CutSuffix(sound, mark); ok {
			return base, mark
		}
	}
	return sound, ""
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
	left, leftPhonation := cutPhonation(a)
	right, rightPhonation := cutPhonation(b)
	if leftPhonation != "" || rightPhonation != "" {
		return min(unrelatedMax, Distance(left, right)+phonations[[2]string{leftPhonation, rightPhonation}]+phonations[[2]string{rightPhonation, leftPhonation}])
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
		if value, ok := mannerDistance[[2]Manner{a.manner, b.manner}]; ok {
			distance += value
		} else {
			distance += mannerDistance[[2]Manner{b.manner, a.manner}]
		}
	}
	if a.voiced != b.voiced {
		distance += voicingPart
	}
	return min(unrelatedMax, distance)
}
