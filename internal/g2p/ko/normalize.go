package ko

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var (
	groupedPattern  = regexp.MustCompile(`[0-9]{1,3}(?:,[0-9]{3})+`)
	ellipsisPattern = regexp.MustCompile(`\.{2,}`)
	phonePattern    = regexp.MustCompile(`\b(0[0-9]{1,2}|15(?:44|66|77|88|99)|16(?:44|61|66|70|88)|1899)-([0-9]{3,4})(?:-([0-9]{4}))?\b`)
	covidPattern    = regexp.MustCompile(`(?i)(covid|코로나)\s?-?\s?19`)
	datePattern     = regexp.MustCompile(`\b([12][0-9]{3})([-./])\s?(1[0-2]|0?[1-9])[-./]\s?(3[01]|[12][0-9]|0?[1-9])\b\.?`)
	clockPattern    = regexp.MustCompile(`\b([01]?[0-9]|2[0-4]):([0-5][0-9])(?::([0-5][0-9]))?\b`)
	eventPattern    = regexp.MustCompile(`([0-9]{1,2})[·ㆍ・]([0-9]{1,2})`)
	fractionPattern = regexp.MustCompile(`(^|[^0-9/])([0-9]{1,3})/([0-9]{1,3})($|[^0-9/])`)
	scorePattern    = regexp.MustCompile(`([0-9]+)\s?(?::|대|\s대\s)\s?([0-9]+)`)
	minusPattern    = regexp.MustCompile(`(^|[\s(])[-−]([0-9])`)
	moneyAfter      = regexp.MustCompile(`([0-9])\s?([$€£¥₩])`)
	moneyPattern    = regexp.MustCompile(`(?:US)?([$€£¥₩])\s?([0-9]+(?:\.[0-9]+)?)(\s?[십백천만억조]*)`)
	speedPattern    = regexp.MustCompile(`(?:[시초]속 ?)?([0-9]+(?:\.[0-9]+)?(?:\s?[-~–]\s?[0-9]+(?:\.[0-9]+)?)?)\s?(km/h|kph|mph|m/s)`)
	fahrenheit      = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)\s?°F`)
	unitPattern     = regexp.MustCompile(`([0-9])\s?(km2|m2|cm2|mm2|km3|m3|cm3|km|kg|mg|cm|mm|nm|ml|mL|kWh|kW|MW|GW|GHz|MHz|kHz|Hz|kcal|cal|dB|TB|GB|MB|KB|kB|ha|ft|lb|°C|%p|%|°|m|g|L|l|W|V)($|[^A-Za-z0-9])`)
	numberPattern   = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)*(?:\s?[-~–]\s?[0-9]+(?:\.[0-9]+)?)?`)
	rangePattern    = regexp.MustCompile(`\s?[-~–]\s?`)
	labelPattern    = regexp.MustCompile(`^번 ?(?:출구|문제|버스|국도|선수|타자|승강장|게이트|채널|트랙|도로|홀|우주인|후보|문항|척추|염색체|지방도)`)
)

var (
	unitNames = map[string]string{
		"km2": "제곱킬로미터", "m2": "제곱미터", "cm2": "제곱센티미터", "mm2": "제곱밀리미터", "km3": "세제곱킬로미터", "m3": "세제곱미터", "cm3": "세제곱센티미터",
		"km": "킬로미터", "kg": "킬로그램", "mg": "밀리그램", "cm": "센티미터", "mm": "밀리미터", "nm": "나노미터", "ml": "밀리리터", "mL": "밀리리터",
		"kWh": "킬로와트시", "kW": "킬로와트", "MW": "메가와트", "GW": "기가와트", "GHz": "기가헤르츠", "MHz": "메가헤르츠", "kHz": "킬로헤르츠", "Hz": "헤르츠",
		"kcal": "킬로칼로리", "cal": "칼로리", "dB": "데시벨", "TB": "테라바이트", "GB": "기가바이트", "MB": "메가바이트", "KB": "킬로바이트", "kB": "킬로바이트",
		"ha": "헥타르", "ft": "피트", "lb": "파운드", "°C": "도", "°": "도", "%p": "퍼센트포인트", "%": "퍼센트", "m": "미터", "g": "그램", "L": "리터", "l": "리터", "W": "와트", "V": "볼트",
	}
	currencies     = map[string]string{"$": "달러", "€": "유로", "£": "파운드", "¥": "엔", "₩": "원"}
	speeds         = map[string][2]string{"km/h": {"시속 ", "킬로미터"}, "kph": {"시속 ", "킬로미터"}, "mph": {"시속 ", "마일"}, "m/s": {"초속 ", "미터"}}
	signs          = strings.NewReplacer("&", " 앤드 ", "+", " 플러스 ", "×", " 곱하기 ", "÷", " 나누기 ", "@", " 골뱅이 ", "∼", "~", "〜", "~", "⁄", "/")
	numbersByDigit = words("112 119 911 114")
)

func Normalize(text string) string {
	text = signs.Replace(foldLatin(norm.NFKC.String(strings.ReplaceAll(text, "ㆍ", "·"))))
	text = ellipsisPattern.ReplaceAllString(text, "…")
	text = covidPattern.ReplaceAllString(text, "$1 일구")
	text = joinedLatin.ReplaceAllStringFunc(text, readJoinedLatin)
	text = replaceGroups(phonePattern, text, func(m []string) string {
		return strings.TrimSpace(digitwise(m[1]) + " " + digitwise(m[2]) + " " + digitwise(m[3]))
	})
	text = groupedPattern.ReplaceAllStringFunc(text, func(match string) string { return strings.ReplaceAll(match, ",", "") })
	text = replaceGroups(datePattern, text, func(m []string) string {
		return m[1] + "년 " + strings.TrimPrefix(m[3], "0") + "월 " + strings.TrimPrefix(m[4], "0") + "일"
	})
	text = replaceGroups(clockPattern, text, func(m []string) string {
		result := cmp.Or(strings.TrimPrefix(m[1], "0"), "0") + "시"
		if m[2] != "00" {
			result += " " + strings.TrimPrefix(m[2], "0") + "분"
		}
		if m[3] != "" {
			result += " " + cmp.Or(strings.TrimPrefix(m[3], "0"), "0") + "초"
		}
		return result
	})
	text = replaceGroups(eventPattern, text, func(m []string) string { return digitwise(m[1] + m[2]) })
	text = fractionPattern.ReplaceAllString(text, "$1$3 분의 $2$4")
	text = replaceGroups(scorePattern, text, func(m []string) string { return sinoNumber(m[1]) + " 대 " + sinoNumber(m[2]) })
	text = minusPattern.ReplaceAllString(text, "${1}마이너스 $2")
	text = replaceGroups(moneyPattern, text, func(m []string) string { return m[2] + m[3] + " " + currencies[m[1]] })
	text = replaceGroups(moneyAfter, text, func(m []string) string { return m[1] + " " + currencies[m[2]] })
	text = replaceGroups(speedPattern, text, func(m []string) string { return speeds[m[2]][0] + m[1] + " " + speeds[m[2]][1] })
	text = fahrenheit.ReplaceAllString(text, "화씨 ${1}도")
	text = replaceGroups(unitPattern, text, func(m []string) string { return m[1] + " " + unitNames[m[2]] + m[3] })
	return readLatin(readNumbers(text))
}

func foldLatin(text string) string {
	return strings.Map(func(r rune) rune {
		if r > unicode.MaxASCII && unicode.Is(unicode.Latin, r) {
			return []rune(norm.NFD.String(string(r)))[0]
		}
		return r
	}, text)
}

func replaceGroups(pattern *regexp.Regexp, text string, replace func([]string) string) string {
	return pattern.ReplaceAllStringFunc(text, func(match string) string { return replace(pattern.FindStringSubmatch(match)) })
}

func readNumbers(text string) string {
	var b strings.Builder
	last := 0
	for _, at := range numberPattern.FindAllStringIndex(text, -1) {
		if at[0] < last {
			continue
		}
		before, after := text[:at[0]], text[at[1]:]
		b.WriteString(text[last:at[0]])
		spoken, used := readNumber(before, text[at[0]:at[1]], after)
		b.WriteString(spoken)
		last = at[1] + used
	}
	return b.String() + text[last:]
}

func readNumber(before, number, after string) (spoken string, used int) {
	number, low, join := splitRange(number, after)
	follow := strings.TrimPrefix(after, " ")
	gap := len(after) - len(follow)
	unit, counted := findCounter(follow)
	if value := nativeValue(before, number, follow, unit); value > 0 {
		spoken = nativeNumber(value, true)
		if unit.name == "번째" && value == 1 {
			spoken = "첫"
		}
		if from, err := strconv.Atoi(low); err == nil && from > 0 && from < 100 {
			spoken = nativeNumber(from, false) + join + spoken
		}
		return spoken + " ", gap
	}
	multiplied := after != "" && strings.ContainsRune("십백천만억조", []rune(after)[0]) && !strings.HasPrefix(after, "조각")
	switch {
	case multiplied && number == "1" && startsWithAny(after, []string{"십", "백", "천", "만"}):
	case unit.name == "월" && number == "6":
		spoken = "유"
	case unit.name == "월" && number == "10":
		spoken = "시"
	case !counted && numbersByDigit[number], endsLatin(before) && len(number) > 3 && !strings.Contains(number, "."):
		spoken = digitwise(number)
	default:
		spoken = decimalNumber(number)
	}
	if low != "" {
		spoken = decimalNumber(low) + join + spoken
	}
	next := []rune(hangulPrefix(follow))
	attached := multiplied || len(next) == 0 || counted && unit.limit == 0 && len([]rune(unit.name)) == 1 ||
		!counted && (endsLatin(before) || particleEnd(next) || strings.ContainsRune("라였입인", next[0]))
	if gap == 0 && !attached {
		spoken += " "
	}
	return spoken, 0
}

func hangulPrefix(text string) string {
	if end := strings.IndexFunc(text, func(r rune) bool { return !isHangul(r) }); end >= 0 {
		return text[:end]
	}
	return text
}

func splitRange(number, after string) (high, low, join string) {
	at := rangePattern.FindStringIndex(number)
	if at == nil {
		return number, "", ""
	}
	low, high = number[:at[0]], number[at[1]:]
	from, _ := strconv.ParseFloat(low, 64)
	to, _ := strconv.ParseFloat(high, 64)
	if !strings.Contains(number, "~") && (from >= to || startsWithAny(after, []string{"로 ", "으로 "})) {
		return high, low, " 대 "
	}
	return high, low, "에서 "
}

func nativeValue(before, number, follow string, unit counter) int {
	value, err := strconv.Atoi(number)
	switch {
	case err != nil || value >= unit.limit || number[0] == '0', strings.HasSuffix(strings.TrimSpace(before), "제"), endsLatin(before),
		unit.name == "번" && labelPattern.MatchString(follow),
		unit.name == "대" && (value%10 == 0 || standsBeforeNoun(strings.TrimPrefix(follow, "대"))):
		return 0
	}
	return value
}

func standsBeforeNoun(rest string) bool {
	noun, spaced := strings.CutPrefix(rest, " ")
	r := []rune(noun)
	return spaced && len(r) > 0 && isHangul(r[0]) && !startsWithAny(noun, []string{"중", "이상", "이하", "정도", "가량", "더", "모두", "미만"})
}

func endsLatin(text string) bool {
	return text != "" && isLatin(rune(text[len(text)-1]))
}

func isLatin(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }

func decimalNumber(number string) string {
	parts := strings.Split(number, ".")
	result := sinoNumber(parts[0])
	for _, part := range parts[1:] {
		result += "쩜" + digitwise(part)
	}
	return result
}
