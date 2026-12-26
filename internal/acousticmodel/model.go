package acousticmodel

import (
	"fmt"
	"math"
	"strings"

	"github.com/yh2237/UtauTTS/internal/modelstore"
	"github.com/yh2237/UtauTTS/internal/nn"
	"github.com/yh2237/UtauTTS/internal/safetensors"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

var (
	EnglishFromFile    = modelstore.Loader("english-acoustic-v1", "acoustic", "en", load)
	ChineseFromFile    = modelstore.Loader("chinese-acoustic-v1", "acoustic", "zh", load)
	SpanishFromFile    = modelstore.Loader("spanish-acoustic-v1", "acoustic", "es", load)
	PortugueseFromFile = modelstore.Loader("portuguese-acoustic-v1", "acoustic", "pt", load)
)

func English() (*Model, error) { return EnglishFromFile("") }

const (
	frameMS       = 10.0
	modelOrders   = 24
	voicedFloorDB = -35.0
)

type Model struct {
	ID         string
	predictor  predictor
	normalizer normalizer
}

func load(data []byte) (*Model, error) {
	tensors, metadata, err := safetensors.Read(data)
	if err != nil {
		return nil, err
	}
	w := nn.NewWeights(tensors)
	model := &Model{ID: metadata["id"], predictor: loadPredictor(w, strings.Fields(metadata["phones"])), normalizer: loadNormalizer(w)}
	if err := w.Err(); err != nil {
		return nil, fmt.Errorf("acoustic model: %w", err)
	}
	return model, nil
}

func (m *Model) Envelope(phones []Phone, adaptation *Adaptation) spectralenvelope.Track {
	coefficients, levels := m.predictor.predict(phones)
	levels = relativeLevels(levels)
	voiced := make([]bool, len(levels))
	for _, phone := range phones {
		for frame := max(0, int(math.Round(phone.StartMS/frameMS))); frame < min(len(voiced), int(math.Round(phone.EndMS/frameMS))); frame++ {
			voiced[frame] = phone.Voiced
		}
	}
	adapted := make([]float64, 0, len(levels)*bankOrders)
	for frame, level := range levels {
		adapted = append(adapted, adaptation.transform(voiced[frame]).apply(adaptationInput(coefficients[frame*modelOrders:(frame+1)*modelOrders], level))...)
	}
	return spectralenvelope.FromCepstrum(adapted, levels, voiced, frameMS)
}

func relativeLevels(levelsDB []float64) []float64 {
	if len(levelsDB) == 0 {
		return nil
	}
	speechDB := spectralenvelope.SpeechLevelDB(levelsDB)
	result := make([]float64, len(levelsDB))
	for i, v := range levelsDB {
		result[i] = v - speechDB
	}
	return result
}

func clamp(value, low, high float64) float64 { return min(max(low, value), high) }
