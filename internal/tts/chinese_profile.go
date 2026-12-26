package tts

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/g2p/zh"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type chineseProfile struct{ defaultWaveformProfile }

func (chineseProfile) LevelsSourcePitch() bool { return true }

func (chineseProfile) SingleCV([]voicebank.Selection) bool { return false }

func (chineseProfile) InnerPauseFactors() map[string]float64 {
	return map[string]float64{
		linguistics.PauseKindOther:    0.7,
		linguistics.PauseKindComma:    1.5,
		linguistics.PauseKindPeriod:   2.5,
		linguistics.PauseKindQuestion: 2.5,
	}
}

func (chineseProfile) PhoneLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error) {
	lengths, err := chinesePhoneLengthsMS(cfg, morae)
	if err != nil {
		return nil, err
	}
	result := make([][]float64, len(morae))
	for i, m := range morae {
		if !m.Pause {
			result[i] = splitChineseLengths(m, lengths[i])
		}
	}
	if cfg.MoraDurationMS > 0 {
		for _, values := range result {
			for k := range values {
				values[k] *= cfg.MoraDurationMS / plan.DefaultMoraDurationMS
			}
		}
	}
	return result, nil
}

func (chineseProfile) AdjustPredictions(cfg Config, _ *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, _ []prosody.FeatureFrame) ([]prosody.Prediction, error) {
	if len(morae) == 0 || cfg.ProsodyPitchOnly {
		return predictions, nil
	}
	lengths, err := chinesePhoneLengthsMS(cfg, morae)
	if err != nil {
		return nil, err
	}
	split := make([][]float64, len(morae))
	for i, m := range morae {
		split[i] = splitChineseLengths(m, lengths[i])
	}
	result := make([]prosody.Prediction, len(morae))
	copy(result, predictions)
	for i, duration := range syllableDurationsMS(morae, split) {
		if result[i].DurationFactor <= 0 {
			result[i].DurationFactor = 1
		}
		if !morae[i].Pause {
			result[i].DurationFactor *= max(60, duration) / plan.DefaultMoraDurationMS
		}
	}
	return result, nil
}

func (chineseProfile) DefaultPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, _ bool) (*render.PitchCurve, error) {
	if len(morae) == 0 || len(timings) != len(morae) || durationMS <= 0 || cfg.NoDefaultPitch || cfg.IntonationStrength <= 0 {
		return nil, nil
	}
	model, err := phoneprosody.FromFile(linguistics.LanguageChinese, cfg.ProsodyModelPath)
	if err != nil {
		return nil, err
	}
	lengths, err := (chineseProfile{}).PhoneLengthsMS(cfg, morae)
	if err != nil {
		return nil, err
	}
	phones, starts := chinesePhones(morae)
	for i, timing := range timings {
		for j := starts[i]; j < starts[i+1]; j++ {
			phones[j].StartMS, phones[j].EndMS = timing.StartMS, timing.StartMS+timing.DurationMS
		}
	}
	placed := make([]bool, len(phones))
	for _, timing := range plan.VowelAlignedPhones(morae, lengths, timings) {
		index := starts[timing.Position+1] - 1
		if timing.Role == "onset" {
			index = starts[timing.Position]
		}
		if !placed[index] {
			phones[index].StartMS, placed[index] = timing.StartMS, true
		}
		phones[index].EndMS = timing.StartMS + timing.DurationMS
	}
	for j := range phones[:len(phones)-1] {
		if phones[j].Pause {
			phones[j].EndMS = phones[j+1].StartMS
		}
	}
	cents := sentencePitchCents(model, chineseSentences(cfg.Text, morae, phones, starts), durationMS, 0)
	if cents == nil {
		return nil, nil
	}
	factor := cfg.IntonationStrength / settings.Number("intonation_strength")
	for t := range cents {
		cents[t] *= factor
	}
	return &render.PitchCurve{FrameMS: phoneprosody.FrameMS, Cents: cents}, nil
}

func chinesePhoneLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error) {
	model, err := phoneprosody.FromFile(linguistics.LanguageChinese, cfg.ProsodyModelPath)
	if err != nil {
		return nil, err
	}
	phones, starts := chinesePhones(morae)
	pauses := pauseContext(cfg, chineseProfile{})
	for i, m := range morae {
		if m.Pause {
			phones[starts[i]].EndMS = cfg.PauseDurationMS * pauses.Factor(morae, i)
		}
	}
	return sentenceLengthsMS(model, chineseSentences(cfg.Text, morae, phones, starts), starts), nil
}

const chineseGlideMaxMS, chineseGlideShare = 60.0, 0.35

func splitChineseLengths(m linguistics.Mora, lengths []float64) []float64 {
	if m.Pause {
		return lengths
	}
	result := linguistics.MandarinRhymeShares(m.Phones)
	rhyme, onset := lengths[len(lengths)-1], 0.0
	if len(lengths) > 1 {
		onset = lengths[0]
	} else if m.Consonant != "" {
		onset = min(chineseGlideMaxMS, rhyme*chineseGlideShare)
		rhyme -= onset
	}
	coda := 0.0
	for _, phone := range m.Phones {
		if phone.Role == "coda" {
			coda = 0.4
		}
	}
	for k, phone := range m.Phones {
		switch phone.Role {
		case "onset":
			result[k] = onset
		case "coda":
			result[k] = rhyme * coda
		default:
			result[k] *= rhyme * (1 - coda)
		}
	}
	return result
}

func chinesePhones(morae []linguistics.Mora) ([]phoneprosody.Phone, []int) {
	tones := zh.SurfaceTones(morae)
	var phones []phoneprosody.Phone
	starts := make([]int, len(morae)+1)
	for i, m := range morae {
		starts[i] = len(phones)
		if m.Pause {
			phones = append(phones, phoneprosody.Phone{Pause: true})
			continue
		}
		initial, final := chineseInitialFinal(m)
		if initial != "" {
			phones = append(phones, phoneprosody.Phone{Symbol: initial, Role: "onset", Word: m.WordIndex})
		}
		tone := tones[i]
		if tone < 1 || tone > 5 {
			tone = 5
		}
		phones = append(phones, phoneprosody.Phone{Symbol: final + string(rune('0'+tone)), Role: "nucleus", Word: m.WordIndex})
	}
	starts[len(morae)] = len(phones)
	return phones, starts
}

func chineseSentences(text string, morae []linguistics.Mora, phones []phoneprosody.Phone, starts []int) []phoneSentence {
	var sentences []phoneSentence
	add := func(first, end int, question bool) {
		for first < end && phones[first].Pause {
			first++
		}
		for first < end && phones[end-1].Pause {
			end--
		}
		if first < end {
			sentences = append(sentences, phoneSentence{first: first, Sentence: phoneprosody.Sentence{Phones: phones[first:end], Question: question}})
		}
	}
	first := 0
	for i, m := range morae {
		if m.PauseKind == linguistics.PauseKindPeriod || m.PauseKind == linguistics.PauseKindQuestion {
			add(first, starts[i], m.PauseKind == linguistics.PauseKindQuestion)
			first = starts[i+1]
		}
	}
	add(first, len(phones), finalPhraseIsQuestion(text))
	return sentences
}

func chineseInitialFinal(m linguistics.Mora) (initial, final string) {
	initial, final = m.Consonant, m.Vowel
	switch initial {
	case "y":
		switch {
		case strings.HasPrefix(final, "i"):
			return "", final
		case strings.HasPrefix(final, "u"):
			return "", "v" + strings.TrimPrefix(final, "u")
		}
		return "", "i" + final
	case "w":
		if final == "u" {
			return "", final
		}
		return "", "u" + final
	case "j", "q", "x":
		if strings.HasPrefix(final, "u") {
			return initial, "v" + strings.TrimPrefix(final, "u")
		}
	case "z", "c", "s":
		if final == "i" {
			return initial, "ii"
		}
	case "zh", "ch", "sh", "r":
		if final == "i" {
			return initial, "iii"
		}
	}
	switch final {
	case "iu":
		final = "iou"
	case "ui":
		final = "uei"
	case "un":
		final = "uen"
	case "ue":
		final = "ve"
	}
	return initial, final
}
