package prosody

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

const (
	MoraDurationFormatV1 = "utautts-mora-duration-v1"
	MoraDurationVersion  = 1
)

var durationNumericFeatureNames = []string{
	"position", "position2", "from_end", "pause", "duration_scale",
	"question", "prev_pause", "next_pause", "prev2_pause", "next2_pause",
	"is_final", "accent_high", "accent_phrase_start", "accent_phrase_end",
	"word_start", "word_end", "accent_position", "accent_from_end",
	"accent_nucleus_position", "special_mora", "prev_special", "next_special",
}

const durationNumericFeatureCount = 22

type DurationMora struct {
	Text                  string
	Vowel                 string
	Consonant             string
	Pause                 bool
	PauseKind             string
	DurationScale         float64
	AccentHigh            bool
	AccentPhraseStart     bool
	AccentPhraseEnd       bool
	WordStart             bool
	WordEnd               bool
	AccentPosition        float64
	AccentFromEnd         float64
	AccentNucleusPosition float64
	AccentType            string
}

type DurationInput struct {
	Morae    []DurationMora
	Question bool
}

type DurationVocabulary struct {
	Mora       []string `json:"mora"`
	Vowel      []string `json:"vowel"`
	AccentType []string `json:"accent_type"`
}

type MoraDurationBlock struct {
	Dilation   int       `json:"dilation"`
	Weight     []float64 `json:"weight"`
	Bias       []float64 `json:"bias"`
	NormWeight []float64 `json:"norm_weight"`
	NormBias   []float64 `json:"norm_bias"`
}

type MoraDurationMetrics struct {
	Records               int     `json:"records,omitempty"`
	SpokenTokens          int     `json:"spoken_tokens,omitempty"`
	PauseTokens           int     `json:"pause_tokens,omitempty"`
	SpokenMAEMS           float64 `json:"spoken_mae_ms,omitempty"`
	BaselineMAEMS         float64 `json:"baseline_spoken_mae_ms,omitempty"`
	PauseMAEMS            float64 `json:"pause_mae_ms,omitempty"`
	PauseBaselineMAEMS    float64 `json:"baseline_pause_mae_ms,omitempty"`
	DurationMAEMS         float64 `json:"duration_mae_ms,omitempty"`
	BaselineDurationMAEMS float64 `json:"baseline_duration_mae_ms,omitempty"`
	LogMAE                float64 `json:"log_mae,omitempty"`
}

type MoraDurationModel struct {
	Format       string               `json:"format"`
	Version      int                  `json:"version"`
	ID           string               `json:"id,omitempty"`
	Description  string               `json:"description,omitempty"`
	License      string               `json:"license,omitempty"`
	Provenance   *ModelProvenance     `json:"provenance,omitempty"`
	Vocabulary   DurationVocabulary   `json:"vocabulary"`
	Hidden       int                  `json:"hidden"`
	Kernel       int                  `json:"kernel"`
	Blocks       []MoraDurationBlock  `json:"blocks"`
	InputWeight  []float64            `json:"input_weight"`
	InputBias    []float64            `json:"input_bias"`
	NormEps      float64              `json:"norm_eps,omitempty"`
	OutputWeight []float64            `json:"output_weight"`
	OutputBias   float64              `json:"output_bias"`
	MaxLogFactor float64              `json:"max_log_factor,omitempty"`
	Metrics      *MoraDurationMetrics `json:"metrics,omitempty"`
	Training     map[string]any       `json:"training,omitempty"`

	validated bool
}

func (m *MoraDurationModel) Validate() error {
	if m == nil {
		return fmt.Errorf("nil mora duration model")
	}
	if m.Format != MoraDurationFormatV1 {
		return fmt.Errorf("unsupported mora duration format %q, want %q", m.Format, MoraDurationFormatV1)
	}
	if m.Version != MoraDurationVersion {
		return fmt.Errorf("unsupported mora duration version %d", m.Version)
	}
	if m.Hidden < 1 {
		return fmt.Errorf("mora duration hidden must be positive")
	}
	if m.Kernel < 1 || m.Kernel%2 == 0 {
		return fmt.Errorf("mora duration kernel must be a positive odd number")
	}
	if m.NormEps <= 0 || math.IsNaN(m.NormEps) || math.IsInf(m.NormEps, 0) {
		m.NormEps = 1e-5
	}
	if m.MaxLogFactor <= 0 || math.IsNaN(m.MaxLogFactor) || math.IsInf(m.MaxLogFactor, 0) {
		m.MaxLogFactor = math.Log(3)
	}
	if m.MaxLogFactor > 2 {
		return fmt.Errorf("mora duration max_log_factor must not exceed 2")
	}
	for name, values := range map[string][]string{
		"mora": m.Vocabulary.Mora, "vowel": m.Vocabulary.Vowel, "accent_type": m.Vocabulary.AccentType,
	} {
		if len(values) == 0 || values[0] != "<unk>" {
			return fmt.Errorf("mora duration vocabulary %s must start with <unk>", name)
		}
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("mora duration vocabulary %s contains an empty token", name)
			}
		}
	}
	inputDim := DurationFeatureDimension(m.Vocabulary)
	if len(m.InputWeight) != m.Hidden*inputDim {
		return fmt.Errorf("mora duration input weight has %d values, want %d", len(m.InputWeight), m.Hidden*inputDim)
	}
	if len(m.InputBias) != m.Hidden {
		return fmt.Errorf("mora duration input bias has %d values, want %d", len(m.InputBias), m.Hidden)
	}
	if len(m.Blocks) == 0 {
		return fmt.Errorf("mora duration model has no temporal blocks")
	}
	blockWeight := m.Hidden * m.Hidden * m.Kernel
	for index, block := range m.Blocks {
		if block.Dilation < 1 {
			return fmt.Errorf("mora duration block %d has invalid dilation %d", index, block.Dilation)
		}
		if len(block.Weight) != blockWeight || len(block.Bias) != m.Hidden ||
			len(block.NormWeight) != m.Hidden || len(block.NormBias) != m.Hidden {
			return fmt.Errorf("mora duration block %d has invalid dimensions", index)
		}
		if hasInvalidFloat(block.Weight) || hasInvalidFloat(block.Bias) ||
			hasInvalidFloat(block.NormWeight) || hasInvalidFloat(block.NormBias) {
			return fmt.Errorf("mora duration block %d contains non-finite weights", index)
		}
	}
	if len(m.OutputWeight) != m.Hidden {
		return fmt.Errorf("mora duration output weight has %d values, want %d", len(m.OutputWeight), m.Hidden)
	}
	if math.IsNaN(m.OutputBias) || math.IsInf(m.OutputBias, 0) {
		return fmt.Errorf("mora duration output bias is not finite")
	}
	if hasInvalidFloat(m.InputWeight) || hasInvalidFloat(m.InputBias) || hasInvalidFloat(m.OutputWeight) {
		return fmt.Errorf("mora duration contains non-finite weights")
	}
	m.validated = true
	return nil
}

func hasInvalidFloat(values []float64) bool {
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return true
		}
	}
	return false
}

func ParseMoraDurationModel(data []byte) (*MoraDurationModel, error) {
	var model MoraDurationModel
	if err := json.Unmarshal(data, &model); err != nil {
		return nil, err
	}
	if model.Format == "" {
		var wrapper struct {
			MoraDuration *MoraDurationModel `json:"mora_duration"`
		}
		if err := json.Unmarshal(data, &wrapper); err != nil {
			return nil, err
		}
		if wrapper.MoraDuration == nil {
			return nil, fmt.Errorf("mora duration model was not found")
		}
		model = *wrapper.MoraDuration
	}
	if err := model.Validate(); err != nil {
		return nil, err
	}
	return &model, nil
}

func LoadMoraDurationModel(path string) (*MoraDurationModel, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	model, err := ParseMoraDurationModel(data)
	if err != nil {
		return nil, fmt.Errorf("load mora duration model %s: %w", path, err)
	}
	return model, nil
}

func DurationFeatureDimension(vocabulary DurationVocabulary) int {
	return durationNumericFeatureCount + 3*len(vocabulary.Mora) + 3*len(vocabulary.Vowel) + len(vocabulary.AccentType)
}

// DurationLabels returns the categorical values used for one mora's context.
func DurationLabels(input DurationInput, index int) (mora, prevMora, nextMora, vowel, prevVowel, nextVowel, accentType string) {
	mora, vowel = durationMoraLabels(input, index)
	prevMora, prevVowel = durationMoraLabels(input, index-1)
	nextMora, nextVowel = durationMoraLabels(input, index+1)
	if index >= 0 && index < len(input.Morae) {
		accentType = strings.TrimSpace(input.Morae[index].AccentType)
		if accentType == "" {
			accentType = "<none>"
		}
	} else {
		accentType = "<none>"
	}
	return
}

func durationMoraLabels(input DurationInput, index int) (mora, vowel string) {
	if index < 0 {
		return "<bos>", "<bos>"
	}
	if index >= len(input.Morae) {
		return "<eos>", "<eos>"
	}
	current := input.Morae[index]
	if current.Pause {
		return "<pause>", "<pause>"
	}
	mora = strings.TrimSpace(current.Text)
	if mora == "" {
		mora = "<none>"
	}
	vowel = strings.TrimSpace(current.Vowel)
	if vowel == "" {
		vowel = "<none>"
	}
	return
}

func durationSpecial(mora DurationMora) bool {
	if mora.Pause {
		return false
	}
	return mora.Vowel == "n" || mora.Vowel == "cl" || mora.Text == "ー" || mora.Text == "っ" || mora.Text == "ッ"
}

var durationAccentKinds = [...]string{"heiban", "before", "nucleus", "after"}

func appendDurationOneHot(dst []float32, vocabulary []string, value string) []float32 {
	index := 0
	for i, candidate := range vocabulary {
		if candidate == value {
			index = i
			break
		}
	}
	n := len(vocabulary)
	offset := len(dst)
	dst = slices.Grow(dst, n)[:offset+n]
	clear(dst[offset:])
	dst[offset+index] = 1
	return dst
}

func BuildDurationFeatures(vocabulary DurationVocabulary, input DurationInput, index int) []float32 {
	features := make([]float32, 0, DurationFeatureDimension(vocabulary))
	return buildDurationFeaturesInto(features, vocabulary, input, index)
}

func buildDurationFeaturesInto(features []float32, vocabulary DurationVocabulary, input DurationInput, index int) []float32 {
	features = features[:0]
	dim := DurationFeatureDimension(vocabulary)
	morae := input.Morae
	if index < 0 || index >= len(morae) {
		features = slices.Grow(features, dim)[:dim]
		clear(features)
		return features
	}
	current := morae[index]
	position := 0.0
	if len(morae) > 1 {
		position = float64(index) / float64(len(morae)-1)
	}
	fromEnd := 1 - position
	previousPause := index > 0 && morae[index-1].Pause
	nextPause := index+1 < len(morae) && morae[index+1].Pause
	previous2Pause := index > 1 && morae[index-2].Pause
	next2Pause := index+2 < len(morae) && morae[index+2].Pause
	durationScale := current.DurationScale
	if durationScale <= 0 {
		durationScale = 1
	}
	question := 0.0
	if input.Question {
		question = 1
	}
	pause := 0.0
	if current.Pause {
		pause = 1
	}
	isFinal := 0.0
	if index == len(morae)-1 {
		isFinal = 1
	}
	accentHigh := boolFloat(current.AccentHigh)
	accentStart := boolFloat(current.AccentPhraseStart)
	accentEnd := boolFloat(current.AccentPhraseEnd)
	wordStart := boolFloat(current.WordStart)
	wordEnd := boolFloat(current.WordEnd)
	special := boolFloat(durationSpecial(current))
	prevSpecial := false
	if index > 0 {
		prevSpecial = durationSpecial(morae[index-1])
	}
	nextSpecial := false
	if index+1 < len(morae) {
		nextSpecial = durationSpecial(morae[index+1])
	}
	features = append(features,
		float32(position), float32(position*position), float32(fromEnd),
		float32(pause), float32(durationScale), float32(question),
		float32(boolFloat(previousPause)), float32(boolFloat(nextPause)), float32(boolFloat(previous2Pause)), float32(boolFloat(next2Pause)),
		float32(isFinal), float32(accentHigh), float32(accentStart), float32(accentEnd),
		float32(wordStart), float32(wordEnd), float32(current.AccentPosition), float32(current.AccentFromEnd),
		float32(current.AccentNucleusPosition), float32(special), float32(boolFloat(prevSpecial)), float32(boolFloat(nextSpecial)),
	)
	mora, prevMora, nextMora, vowel, prevVowel, nextVowel, accentType := DurationLabels(input, index)
	features = appendDurationOneHot(features, vocabulary.Mora, mora)
	features = appendDurationOneHot(features, vocabulary.Mora, prevMora)
	features = appendDurationOneHot(features, vocabulary.Mora, nextMora)
	features = appendDurationOneHot(features, vocabulary.Vowel, vowel)
	features = appendDurationOneHot(features, vocabulary.Vowel, prevVowel)
	features = appendDurationOneHot(features, vocabulary.Vowel, nextVowel)
	features = appendDurationOneHot(features, vocabulary.AccentType, accentType)
	return features
}

func boolFloat(value bool) float64 {
	if value {
		return 1
	}
	return 0
}

func DurationInputFromMorae(morae []linguistics.Mora, features []FeatureFrame, question bool) DurationInput {
	input := DurationInput{Morae: make([]DurationMora, len(morae)), Question: question}
	for index, mora := range morae {
		item := DurationMora{
			Text: mora.Text, Vowel: mora.Vowel, Consonant: mora.Consonant,
			Pause: mora.Pause, PauseKind: mora.PauseKind, DurationScale: mora.DurationScale,
		}
		if index < len(features) {
			frame := features[index]
			item.AccentHigh = frame["accent_high"] >= 0.5
			item.AccentPhraseStart = frame["accent_phrase_start"] >= 0.5
			item.AccentPhraseEnd = frame["accent_phrase_end"] >= 0.5
			item.WordStart = frame["word_start"] >= 0.5
			item.WordEnd = frame["word_end"] >= 0.5
			item.AccentPosition = frame["accent_position"]
			item.AccentFromEnd = frame["accent_from_end"]
			item.AccentNucleusPosition = frame["accent_nucleus_position"]
			for _, kind := range durationAccentKinds {
				if frame["accent_type="+kind] >= 0.5 {
					item.AccentType = kind
					break
				}
			}
		}
		input.Morae[index] = item
	}
	return input
}

func (m *MoraDurationModel) Predict(input DurationInput) []float64 {
	n := len(input.Morae)
	if m == nil || !m.validated || n == 0 {
		return nil
	}
	inputDim := DurationFeatureDimension(m.Vocabulary)
	hidden := m.Hidden
	kernel := m.Kernel
	h := make([]float64, n*hidden)
	features := make([]float32, 0, inputDim)
	for t := 0; t < n; t++ {
		features = buildDurationFeaturesInto(features, m.Vocabulary, input, t)
		if len(features) != inputDim {
			return nil
		}
		base := t * hidden
		for out := 0; out < hidden; out++ {
			sum := m.InputBias[out]
			offset := out * inputDim
			for j, value := range features {
				if value != 0 {
					sum += m.InputWeight[offset+j] * float64(value)
				}
			}
			h[base+out] = gelu64(sum)
		}
	}
	next := make([]float64, n*hidden)
	row := make([]float64, hidden)
	for _, block := range m.Blocks {
		for t := 0; t < n; t++ {
			for out := 0; out < hidden; out++ {
				sum := block.Bias[out]
				for in := 0; in < hidden; in++ {
					weightOffset := (out*hidden + in) * kernel
					for k := 0; k < kernel; k++ {
						src := t + (k-kernel/2)*block.Dilation
						if src < 0 || src >= n {
							continue
						}
						sum += block.Weight[weightOffset+k] * h[src*hidden+in]
					}
				}
				row[out] = sum
			}
			mean := 0.0
			for _, value := range row {
				mean += value
			}
			mean /= float64(hidden)
			variance := 0.0
			for _, value := range row {
				diff := value - mean
				variance += diff * diff
			}
			inv := 1 / math.Sqrt(variance/float64(hidden)+m.NormEps)
			for out := 0; out < hidden; out++ {
				normalized := (row[out]-mean)*inv*block.NormWeight[out] + block.NormBias[out]
				next[t*hidden+out] = h[t*hidden+out] + gelu64(normalized)
			}
		}
		h, next = next, h
	}
	logits := make([]float64, n)
	for t := 0; t < n; t++ {
		sum := m.OutputBias
		for out := 0; out < hidden; out++ {
			sum += m.OutputWeight[out] * h[t*hidden+out]
		}
		logits[t] = clampFloat(sum, -m.MaxLogFactor, m.MaxLogFactor)
	}
	var spoken []float64
	for t := 0; t < n; t++ {
		if !input.Morae[t].Pause {
			spoken = append(spoken, logits[t])
		}
	}
	if len(spoken) > 0 {
		center := median(spoken)
		for t := 0; t < n; t++ {
			if !input.Morae[t].Pause {
				logits[t] = clampFloat(logits[t]-center, -m.MaxLogFactor, m.MaxLogFactor)
			}
		}
	}
	factors := make([]float64, n)
	for t := range logits {
		factors[t] = math.Exp(logits[t])
	}
	return factors
}

func gelu64(value float64) float64 {
	return 0.5 * value * (1 + math.Erf(value/math.Sqrt2))
}

func clampFloat(value, low, high float64) float64 {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
