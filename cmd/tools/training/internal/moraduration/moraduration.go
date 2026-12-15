package moraduration

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/yh2237/UtauTTS/internal/prosody"
)

type Token struct {
	Mora           string  `json:"mora"`
	Vowel          string  `json:"vowel"`
	Pause          bool    `json:"pause"`
	DurationMS     float64 `json:"duration_ms"`
	AccentPosition int     `json:"accent_phrase_position"`
	AccentLength   int     `json:"accent_phrase_length"`
	AccentNucleus  int     `json:"accent_nucleus"`
	AccentHigh     bool    `json:"accent_high"`
	AccentStart    bool    `json:"accent_phrase_start"`
	AccentEnd      bool    `json:"accent_phrase_end"`
	WordStart      bool    `json:"word_start"`
	WordEnd        bool    `json:"word_end"`
}

type Record struct {
	Version  int     `json:"version"`
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Language string  `json:"language"`
	Tokens   []Token `json:"tokens"`
}

type Example struct {
	Input       prosody.DurationInput
	Targets     []float64
	Mask        []bool
	Weights     []float64
	SpokenBase  float64
	SpokenCount int
	PauseCount  int
}

func LoadRecords(path string) ([]Record, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var records []Record
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1<<20), 32<<20)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var record Record
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			return nil, fmt.Errorf("decode line %d: %w", lineNo, err)
		}
		if record.Version != 1 || record.ID == "" || len(record.Tokens) == 0 {
			return nil, fmt.Errorf("invalid version-1 record at line %d", lineNo)
		}
		records = append(records, record)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("dataset is empty")
	}
	return records, nil
}

func DatasetSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func fnv1a(value string) uint32 {
	hash := uint32(2166136261)
	for _, b := range []byte(value) {
		hash ^= uint32(b)
		hash *= 16777619
	}
	return hash
}

func Split(records []Record, holdout bool) (train, validation, test []Record) {
	for _, record := range records {
		switch fnv1a(record.ID) % 10 {
		case 0:
			validation = append(validation, record)
		case 1:
			if holdout {
				test = append(test, record)
			} else {
				train = append(train, record)
			}
		default:
			train = append(train, record)
		}
	}
	return
}

func baselineWeight(text, vowel string, scale float64) float64 {
	if scale > 0 {
		return scale
	}
	if vowel == "n" {
		return 0.9
	}
	if text == "ー" {
		return 1.2
	}
	return 1
}

func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

func BuildExample(record Record) (Example, error) {
	count := len(record.Tokens)
	if count == 0 {
		return Example{}, fmt.Errorf("%s has no tokens", record.ID)
	}
	example := Example{
		Input:   prosody.DurationInput{Morae: make([]prosody.DurationMora, count), Question: strings.ContainsAny(record.Text, "?？")},
		Targets: make([]float64, count),
		Mask:    make([]bool, count),
		Weights: make([]float64, count),
	}
	var spokenWeighted []float64
	for index, token := range record.Tokens {
		weight := baselineWeight(token.Mora, token.Vowel, 0)
		example.Weights[index] = weight
		mora := prosody.DurationMora{
			Text: token.Mora, Vowel: token.Vowel, Pause: token.Pause,
			AccentHigh: token.AccentHigh, AccentPhraseStart: token.AccentStart,
			AccentPhraseEnd: token.AccentEnd, WordStart: token.WordStart, WordEnd: token.WordEnd,
		}
		if !token.Pause {
			if token.AccentLength > 0 {
				position := token.AccentPosition
				if position <= 0 {
					position = 1
				}
				mora.AccentPosition = clamp01(float64(position) / float64(token.AccentLength))
				mora.AccentFromEnd = clamp01(float64(token.AccentLength-position) / float64(token.AccentLength))
				mora.AccentNucleusPosition = clamp01(float64(token.AccentNucleus) / float64(token.AccentLength))
				switch {
				case token.AccentNucleus <= 0:
					mora.AccentType = "heiban"
				case position < token.AccentNucleus:
					mora.AccentType = "before"
				case position == token.AccentNucleus:
					mora.AccentType = "nucleus"
				default:
					mora.AccentType = "after"
				}
			} else {
				mora.AccentType = "heiban"
			}
			if token.DurationMS > 0 {
				spokenWeighted = append(spokenWeighted, token.DurationMS/weight)
			}
		}
		example.Input.Morae[index] = mora
	}
	if len(spokenWeighted) == 0 {
		return Example{}, fmt.Errorf("%s has no spoken morae", record.ID)
	}
	example.SpokenBase = median(spokenWeighted)
	if example.SpokenBase <= 0 {
		return Example{}, fmt.Errorf("%s has invalid spoken base", record.ID)
	}
	for index, token := range record.Tokens {
		if token.DurationMS <= 0 {
			continue
		}
		example.Mask[index] = true
		if token.Pause {
			example.PauseCount++
			example.Targets[index] = math.Log(token.DurationMS / 180)
		} else {
			example.SpokenCount++
			example.Targets[index] = math.Log(token.DurationMS / (example.SpokenBase * example.Weights[index]))
		}
	}
	return example, nil
}

func BuildVocabulary(records []Record) (prosody.DurationVocabulary, error) {
	moraList := []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>"}
	vowelList := []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>"}
	accentList := []string{"<unk>", "<none>", "heiban", "before", "nucleus", "after"}
	moraSeen := map[string]bool{}
	vowelSeen := map[string]bool{}
	accentSeen := map[string]bool{}
	for _, value := range moraList {
		moraSeen[value] = true
	}
	for _, value := range vowelList {
		vowelSeen[value] = true
	}
	for _, value := range accentList {
		accentSeen[value] = true
	}
	var extraMora, extraVowel, extraAccent []string
	add := func(seen map[string]bool, target *[]string, value string) {
		if value == "" {
			value = "<none>"
		}
		if seen[value] {
			return
		}
		seen[value] = true
		*target = append(*target, value)
	}
	for _, record := range records {
		example, err := BuildExample(record)
		if err != nil {
			return prosody.DurationVocabulary{}, err
		}
		for index := range example.Input.Morae {
			mora, prevMora, nextMora, vowel, prevVowel, nextVowel, accentType := prosody.DurationLabels(example.Input, index)
			add(moraSeen, &extraMora, mora)
			add(moraSeen, &extraMora, prevMora)
			add(moraSeen, &extraMora, nextMora)
			add(vowelSeen, &extraVowel, vowel)
			add(vowelSeen, &extraVowel, prevVowel)
			add(vowelSeen, &extraVowel, nextVowel)
			add(accentSeen, &extraAccent, accentType)
		}
	}
	sort.Strings(extraMora)
	sort.Strings(extraVowel)
	sort.Strings(extraAccent)
	return prosody.DurationVocabulary{
		Mora:       append(moraList, extraMora...),
		Vowel:      append(vowelList, extraVowel...),
		AccentType: append(accentList, extraAccent...),
	}, nil
}

type Evaluation struct {
	Records               int     `json:"records"`
	SpokenTokens          int     `json:"spoken_tokens"`
	PauseTokens           int     `json:"pause_tokens"`
	SpokenMAEMS           float64 `json:"spoken_mae_ms"`
	BaselineSpokenMAEMS   float64 `json:"baseline_spoken_mae_ms"`
	PauseMAEMS            float64 `json:"pause_mae_ms"`
	BaselinePauseMAEMS    float64 `json:"baseline_pause_mae_ms"`
	DurationMAEMS         float64 `json:"duration_mae_ms"`
	BaselineDurationMAEMS float64 `json:"baseline_duration_mae_ms"`
	LogMAE                float64 `json:"log_mae"`
}

func Evaluate(model *prosody.MoraDurationModel, records []Record) (Evaluation, error) {
	var result Evaluation
	result.Records = len(records)
	if model == nil {
		return result, fmt.Errorf("nil duration model")
	}
	var spokenAbs, spokenBaseAbs, pauseAbs, pauseBaseAbs, logAbs float64
	var logCount int
	for _, record := range records {
		example, err := BuildExample(record)
		if err != nil {
			return result, err
		}
		factors := model.Predict(example.Input)
		if len(factors) != len(record.Tokens) {
			return result, fmt.Errorf("model returned %d factors for %d tokens", len(factors), len(record.Tokens))
		}
		for index, token := range record.Tokens {
			if !example.Mask[index] {
				continue
			}
			factor := factors[index]
			logAbs += math.Abs(math.Log(factor) - example.Targets[index])
			logCount++
			if token.Pause {
				result.PauseTokens++
				predicted := 180 * factor
				baseline := 180.0
				pauseAbs += math.Abs(predicted - token.DurationMS)
				pauseBaseAbs += math.Abs(baseline - token.DurationMS)
			} else {
				result.SpokenTokens++
				base := example.SpokenBase * example.Weights[index]
				predicted := base * factor
				spokenAbs += math.Abs(predicted - token.DurationMS)
				spokenBaseAbs += math.Abs(base - token.DurationMS)
			}
		}
	}
	if result.SpokenTokens > 0 {
		result.SpokenMAEMS = spokenAbs / float64(result.SpokenTokens)
		result.BaselineSpokenMAEMS = spokenBaseAbs / float64(result.SpokenTokens)
	}
	if result.PauseTokens > 0 {
		result.PauseMAEMS = pauseAbs / float64(result.PauseTokens)
		result.BaselinePauseMAEMS = pauseBaseAbs / float64(result.PauseTokens)
	}
	total := result.SpokenTokens + result.PauseTokens
	if total > 0 {
		result.DurationMAEMS = (spokenAbs + pauseAbs) / float64(total)
		result.BaselineDurationMAEMS = (spokenBaseAbs + pauseBaseAbs) / float64(total)
	}
	if logCount > 0 {
		result.LogMAE = logAbs / float64(logCount)
	}
	return result, nil
}
