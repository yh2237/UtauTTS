package tts

import (
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

type durationRules struct {
	predictPause     bool
	individualPhones bool
	absoluteLengths  bool
}

func phoneDurationPredictions(morae []linguistics.Mora, predictions []prosody.Prediction, lengths [][]float64, rules durationRules) []prosody.Prediction {
	result := make([]prosody.Prediction, len(morae))
	copy(result, predictions)
	for i, duration := range syllableDurationsMS(morae, lengths) {
		if result[i].DurationFactor <= 0 {
			result[i].DurationFactor = 1
		}
		if morae[i].Pause {
			if rules.predictPause && len(lengths[i]) > 0 && lengths[i][0] > 0 {
				result[i].DurationFactor *= lengths[i][0] / plan.DefaultPauseDurationMS
			}
			continue
		}
		if rules.individualPhones {
			duration = lengths[i][0]
		} else {
			duration = max(60, duration)
		}
		if rules.absoluteLengths {
			duration /= morae[i].LengthScale()
		}
		result[i].DurationFactor *= duration / plan.DefaultMoraDurationMS
	}
	return result
}

func syllableDurationsMS(morae []linguistics.Mora, lengths [][]float64) []float64 {
	durations := make([]float64, len(morae))
	for i, m := range morae {
		for k, p := range m.Phones {
			if p.Role != "onset" {
				durations[i] += lengths[i][k]
			} else if i > 0 {
				durations[i-1] += lengths[i][k]
			}
		}
	}
	return durations
}
