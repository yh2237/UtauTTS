package es

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/g2p"
)

var (
	esCurrencyPrefix = regexp.MustCompile(`(?i)(US\$|€|\$|£)\s*([0-9]+(?:[.,][0-9]+)*)`)
	esCurrencySuffix = regexp.MustCompile(`(?i)([0-9]+(?:[.,][0-9]+)*)\s*(US\$|€|\$|£)`)
	esDecimalPattern = regexp.MustCompile(`([0-9]+),([0-9]+)`)
	esPercentPattern = regexp.MustCompile(`([0-9]+(?:[.,][0-9]+)*)\s*%`)
	esGroupedPattern = regexp.MustCompile(`\b[0-9]{1,3}(?:[. \x{00a0}\x{202f}][0-9]{3})+\b`)
	esPointPattern   = regexp.MustCompile(`([0-9]+)\.([0-9]+)`)
	esTimePattern    = regexp.MustCompile(`\b([01]?[0-9]|2[0-3]):([0-5][0-9])\b`)
	esDegreePattern  = regexp.MustCompile(`([0-9])\s*º\s*C\b`)
	esOrdinalPattern = regexp.MustCompile(`([0-9]+(?:\.[0-9]{3})*)\.?([ºª]|er\b)`)
	esUnitPattern    = regexp.MustCompile(`([0-9]+)\s*(km/h|km|kg|mg|cm|mm|ml|min|°C|°|m|g|l|L|h)([^\pL]|$)`)
)

var esMeasures = map[string][2]string{
	"km/h": {"kilómetro por hora", "kilómetros por hora"}, "km": {"kilómetro", "kilómetros"}, "kg": {"kilo", "kilos"}, "cm": {"centímetro", "centímetros"},
	"mm": {"milímetro", "milímetros"}, "ml": {"mililitro", "mililitros"}, "m": {"metro", "metros"}, "g": {"gramo", "gramos"},
	"mg": {"miligramo", "miligramos"}, "l": {"litro", "litros"}, "L": {"litro", "litros"}, "h": {"hora", "horas"}, "min": {"minuto", "minutos"},
	"°C": {"grado", "grados"}, "°": {"grado", "grados"},
}

// Normalizeは、スペイン語の通貨記号・小数・割合を語にする。
func Normalize(text string) string {
	text = esDegreePattern.ReplaceAllString(text, "$1 °C")
	text = esOrdinalPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := esOrdinalPattern.FindStringSubmatch(match)
		return spanishOrdinal(parts[1], parts[2])
	})
	text = strings.NewReplacer("º", "o", "ª", "a").Replace(abbreviations.Expand(text))
	text = esCurrencyPrefix.ReplaceAllStringFunc(text, func(match string) string {
		parts := esCurrencyPrefix.FindStringSubmatch(match)
		return spanishCurrencyWords(parts[1], parts[2])
	})
	text = esCurrencySuffix.ReplaceAllStringFunc(text, func(match string) string {
		parts := esCurrencySuffix.FindStringSubmatch(match)
		return spanishCurrencyWords(parts[2], parts[1])
	})
	text = esGroupedPattern.ReplaceAllStringFunc(text, func(match string) string {
		return strings.NewReplacer(".", "", " ", "", "\u00a0", "", "\u202f", "").Replace(match)
	})
	text = esTimePattern.ReplaceAllStringFunc(text, func(match string) string {
		hour, minute, _ := strings.Cut(match, ":")
		if hour = strings.TrimPrefix(hour, "0"); hour == "1" || hour == "21" {
			hour = strings.TrimSuffix(SpanishNumberWords(hour), "o") + "a"
		} else if hour == "" {
			hour = "cero"
		}
		if minute == "00" {
			return hour
		}
		return hour + " y " + strings.TrimPrefix(minute, "0")
	})
	text = esUnitPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := esUnitPattern.FindStringSubmatch(match)
		form := 1
		if parts[1] == "1" {
			form = 0
		}
		return parts[1] + " " + esMeasures[parts[2]][form] + parts[3]
	})
	text = esDecimalPattern.ReplaceAllString(text, "$1 coma $2")
	text = esPointPattern.ReplaceAllString(text, "$1 punto $2")
	text = esPercentPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := esPercentPattern.FindStringSubmatch(match)
		return parts[1] + " por ciento"
	})
	return text
}

var (
	esOrdinals    = strings.Fields("cero primero segundo tercero cuarto quinto sexto séptimo octavo noveno décimo undécimo duodécimo decimotercero decimocuarto decimoquinto decimosexto decimoséptimo decimoctavo decimonoveno")
	esOrdinalTens = strings.Fields("cero décimo vigésimo trigésimo cuadragésimo quincuagésimo sexagésimo septuagésimo octogésimo nonagésimo")
)

func spanishOrdinal(digits, mark string) string {
	n, err := strconv.Atoi(digits)
	if err != nil || n >= 200 {
		return digits
	}
	if n == 0 {
		return digits + "°"
	}
	var words []string
	if n >= 100 {
		words = append(words, "centésimo")
		n %= 100
	}
	if n >= 20 {
		words = append(words, esOrdinalTens[n/10])
		n %= 10
	}
	if n > 0 {
		words = append(words, esOrdinals[n])
	}
	for i, word := range words {
		switch {
		case mark == "ª":
			words[i] = strings.TrimSuffix(word, "o") + "a"
		case mark == "er" && (word == "primero" || word == "tercero"):
			words[i] = strings.TrimSuffix(word, "o")
		}
	}
	return strings.Join(words, " ")
}

func spanishCurrencyWords(symbol, amount string) string {
	integer, fraction := g2p.SplitDecimalComma(amount)
	singular, plural, centsName := "euro", "euros", "céntimos"
	switch strings.ToUpper(symbol) {
	case "US$", "$":
		singular, plural, centsName = "dólar", "dólares", "centavos"
	case "£":
		singular, plural, centsName = "libra", "libras", "peniques"
	}
	if integer == "" || strings.TrimLeft(integer, "0") == "" {
		if cents := spanishCents(fraction); cents != "" {
			return cents + " " + centsName
		}
		return "cero " + plural
	}
	words := integer + " "
	if spanishAmountIsOne(amount) {
		words += singular
	} else {
		words += plural
	}
	if cents := spanishCents(fraction); cents != "" {
		words += " con " + cents + " " + centsName
	}
	return words
}

func spanishCents(fraction string) string {
	if fraction == "" {
		return ""
	}
	if len(fraction) == 1 {
		fraction += "0"
	}
	if len(fraction) > 2 {
		fraction = fraction[:2]
	}
	return strings.TrimLeft(fraction, "0")
}

func spanishAmountIsOne(amount string) bool {
	integer, fraction := g2p.SplitDecimalComma(amount)
	if strings.TrimLeft(integer, "0") != "1" {
		return false
	}
	return strings.Trim(fraction, "0") == ""
}
