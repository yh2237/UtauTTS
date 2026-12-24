package acousticmodel

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

func TestEnglishMatchesPyTorch(t *testing.T) {
	data, err := os.ReadFile("testdata/english-acoustic.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Phones     []Phone
		Predicted  [][]float64
		Track      spectralenvelope.Track
		Normalized [][]float64
		Adapted    [][]float64
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	model, err := English()
	if err != nil {
		t.Fatal(err)
	}
	compare := func(name string, got []float64, want [][]float64, column int) {
		t.Helper()
		width := len(got) / len(want)
		for frame, row := range want {
			for i := column; i < min(column+width, len(row)); i++ {
				if v := got[frame*width+i-column]; math.Abs(v-row[i]) > 2e-3 {
					t.Fatalf("%s: frame %d, value %d = %.4f, want %.4f", name, frame, i, v, row[i])
				}
			}
		}
	}

	coefficients, levels, voiced := model.predictor.predict(fixture.Phones)
	if len(levels) != len(fixture.Predicted) {
		t.Fatalf("predicted %d frames, want %d", len(levels), len(fixture.Predicted))
	}
	compare("predictor", coefficients, fixture.Predicted, 0)
	compare("predicted level", levels, fixture.Predicted, modelOrders)
	for frame, row := range fixture.Predicted {
		if voiced[frame] != (row[modelOrders+1] > 0) {
			t.Fatalf("frame %d: voiced = %v", frame, voiced[frame])
		}
	}

	track := fixture.Track
	normalized := model.normalizer.normalize(track, track.LevelDB)
	compare("normalizer", normalized, fixture.Normalized, 0)

	var frames [2][]adaptationFrame
	inputs := make([][transformInputs]float64, len(track.LevelDB))
	for frame, level := range track.LevelDB {
		inputs[frame] = adaptationInput(normalized[frame*modelOrders:(frame+1)*modelOrders], level)
		class := 0
		if track.Voiced[frame] {
			class = 1
		}
		frames[class] = append(frames[class], adaptationFrame{
			input: inputs[frame], weight: 100 * clamp((level+40)/10, 0, 1),
			output: [bankOrders]float64(spectralenvelope.Cepstrum(track.Row(frame), 1, bankOrders+1)),
		})
	}
	adaptation := &Adaptation{Voiced: fitTransform(frames[1]), Unvoiced: fitTransform(frames[0])}
	var adapted []float64
	var row [bankOrders]float64
	for frame, input := range inputs {
		adaptation.transform(track.Voiced[frame]).applyInto(row[:], input)
		adapted = append(adapted, row[:len(fixture.Adapted[frame])]...)
	}
	compare("adaptation", adapted, fixture.Adapted, 0)
}

func BenchmarkTransformApplyInto(b *testing.B) {
	var tr Transform
	var in [transformInputs]float64
	var out [bankOrders]float64
	b.ReportAllocs()
	for b.Loop() {
		tr.applyInto(out[:], in)
	}
}
