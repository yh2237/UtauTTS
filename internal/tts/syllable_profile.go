package tts

import (
	"fmt"
	"strings"

	"github.com/yh2237/UtauTTS/internal/acousticmodel"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/phoneprosody"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/settings"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type syllableProfile struct {
	defaultWaveformProfile
	prosody            func(path string) (*phoneprosody.Model, error)
	acoustic           func(path string) (*acousticmodel.Model, error)
	interrogatives     map[string]bool
	weakInterrogatives bool
	voiceless          map[string]bool
	open               map[string]bool
	manners            map[string]spectralenvelope.Manner
	loudness           map[string]float64
	levels             syllableLevels
	adaptationTexts    []string
}

type syllableLevels struct {
	phoneDB                             map[string]float64
	stressDB, finalVowelDB, finalCodaDB float64
	slopeDB                             float64
}

func (syllableProfile) LevelsSourcePitch() bool { return true }

func (syllableProfile) SingleCV([]voicebank.Selection) bool { return false }

func (syllableProfile) InnerPauseFactors() map[string]float64 {
	return map[string]float64{
		linguistics.PauseKindComma:    1,
		linguistics.PauseKindPeriod:   2.5,
		linguistics.PauseKindQuestion: 2.5,
	}
}

func (p syllableProfile) PhoneLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error) {
	lengths, err := p.predictLengthsMS(cfg, morae)
	if err != nil {
		return nil, err
	}
	if cfg.MoraDurationMS > 0 {
		for _, values := range lengths {
			for k := range values {
				values[k] *= cfg.MoraDurationMS / plan.DefaultMoraDurationMS
			}
		}
	}
	return lengths, nil
}

func (p syllableProfile) predictLengthsMS(cfg Config, morae []linguistics.Mora) ([][]float64, error) {
	model, err := p.prosody(cfg.ProsodyModelPath)
	if err != nil {
		return nil, err
	}
	phones, starts := p.phones(morae)
	return sentenceLengthsMS(model, phoneSentences(cfg.Text, morae, phones, starts), starts), nil
}

func (p syllableProfile) AdjustPredictions(cfg Config, _ *prosody.Model, morae []linguistics.Mora, predictions []prosody.Prediction, _ []prosody.FeatureFrame) ([]prosody.Prediction, error) {
	if len(morae) == 0 || cfg.ProsodyPitchOnly {
		return predictions, nil
	}
	lengths, err := p.predictLengthsMS(cfg, morae)
	if err != nil {
		return nil, err
	}
	result := make([]prosody.Prediction, len(morae))
	copy(result, predictions)
	for i, duration := range syllableDurationsMS(morae, lengths) {
		if result[i].DurationFactor <= 0 {
			result[i].DurationFactor = 1
		}
		if !morae[i].Pause {
			result[i].DurationFactor *= max(60, duration) / plan.DefaultMoraDurationMS
		} else if lengths[i][0] > 0 {
			result[i].DurationFactor *= lengths[i][0] / plan.DefaultPauseDurationMS
		}
	}
	return result, nil
}

func (p syllableProfile) DefaultPitchCurve(cfg Config, morae []linguistics.Mora, timings []prosody.MoraTiming, durationMS float64, _ bool) (*render.PitchCurve, error) {
	if len(morae) == 0 || len(timings) != len(morae) || durationMS <= 0 || cfg.NoDefaultPitch || cfg.IntonationStrength <= 0 {
		return nil, nil
	}
	model, err := p.prosody(cfg.ProsodyModelPath)
	if err != nil {
		return nil, err
	}
	lengths, err := p.PhoneLengthsMS(cfg, morae)
	if err != nil {
		return nil, err
	}
	phones, starts := p.phones(morae)
	placePhones(phones, starts, morae, lengths, timings)
	cents := sentencePitchCents(model, phoneSentences(cfg.Text, morae, phones, starts), durationMS, 0)
	if cents == nil {
		return nil, nil
	}
	factor := cfg.IntonationStrength / settings.Number("intonation_strength")
	for t := range cents {
		cents[t] *= factor
	}
	return &render.PitchCurve{FrameMS: phoneprosody.FrameMS, Cents: cents}, nil
}

func (p syllableProfile) phones(morae []linguistics.Mora) ([]phoneprosody.Phone, []int) {
	var phones []phoneprosody.Phone
	starts := make([]int, len(morae)+1)
	for i := 0; i < len(morae); {
		if morae[i].Pause {
			starts[i] = len(phones)
			phones = append(phones, phoneprosody.Phone{Pause: true, Mark: phoneMark(morae[i].Text)})
			i++
			continue
		}
		first, word := len(phones), morae[i].WordIndex
		var symbols strings.Builder
		stress := 0
		for ; i < len(morae) && !morae[i].Pause && morae[i].WordIndex == word; i++ {
			starts[i] = len(phones)
			if morae[i].Stress > 0 && stress != 1 {
				stress = morae[i].Stress
			}
			for _, phone := range morae[i].Phones {
				symbols.WriteString(phone.Symbol)
				item := phoneprosody.Phone{Symbol: phone.Symbol, Role: phone.Role, Word: word}
				if phone.Role == "nucleus" {
					item.Stress = morae[i].Stress
				}
				phones = append(phones, item)
			}
		}
		for j := range phones[first:] {
			phones[first+j].Function = stress == 0
			phones[first+j].Interrogative = (stress == 1 || p.weakInterrogatives) && p.interrogatives[symbols.String()]
		}
	}
	starts[len(morae)] = len(phones)
	markWords(phones)
	return phones, starts
}

func (p syllableProfile) EnvelopeTarget(cfg Config) (render.EnvelopeTarget, error) {
	model, err := p.acoustic(cfg.AcousticModelPath)
	if err != nil {
		return nil, fmt.Errorf("load acoustic model: %w", err)
	}
	adaptation, err := resolveVoiceAdaptation(cfg, model, p.adaptationTexts)
	if err != nil {
		return nil, err
	}
	return func(synthesis *plan.Plan) *spectralenvelope.Target {
		phones := make([]acousticmodel.Phone, len(synthesis.PhoneTimings))
		targets := make([]spectralenvelope.Phone, len(phones))
		for i, timing := range synthesis.PhoneTimings {
			mora, start := synthesis.Morae[timing.Position], synthesis.LeadingMarginMS+timing.StartMS
			end, voiced := start+timing.DurationMS, !p.voiceless[timing.Symbol]
			phones[i] = acousticmodel.Phone{Symbol: timing.Symbol, Role: timing.Role, Stress: mora.Stress, Word: mora.WordIndex, Voiced: voiced, StartMS: start, EndMS: end}
			targets[i] = spectralenvelope.Phone{StartMS: start, EndMS: end, Manner: spectralenvelope.Vowel, Voiced: voiced, Open: p.open[timing.Symbol], Loudness: p.loudness[timing.Symbol]}
			if manner, ok := p.manners[timing.Symbol]; ok {
				targets[i].Manner = manner
			}
		}
		return &spectralenvelope.Target{Track: model.Envelope(phones, adaptation), Phones: targets, Approximate: linguistics.KanaApproximation(synthesis.Phonemizer)}
	}, nil
}

func (p syllableProfile) PhoneLevelsDB(_ Config, morae []linguistics.Mora) []float64 {
	var levels []float64
	for start := 0; start < len(morae); start++ {
		first, lastVowel := len(levels), -1
		for ; start < len(morae) && !morae[start].Pause; start++ {
			for _, phone := range morae[start].Phones {
				level := p.levels.phoneDB[phone.Symbol]
				if phone.Role == "nucleus" {
					lastVowel = len(levels)
					if morae[start].Stress == 1 {
						level += p.levels.stressDB
					}
				}
				levels = append(levels, level)
			}
		}
		phrase := levels[first:]
		for i := range phrase {
			switch {
			case first+i == lastVowel:
				phrase[i] += p.levels.finalVowelDB
			case first+i > lastVowel:
				phrase[i] += p.levels.finalCodaDB
			}
			if len(phrase) > 1 {
				phrase[i] -= p.levels.slopeDB * (float64(i)/float64(len(phrase)-1) - 0.5)
			}
		}
	}
	return levels
}
