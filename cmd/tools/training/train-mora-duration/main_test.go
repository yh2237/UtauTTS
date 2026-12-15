package main

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/gograd/autograd"
	"github.com/yh2237/gograd/tensor"
)

func TestRuntimeMatchesTrainingForward(t *testing.T) {
	vocabulary := prosody.DurationVocabulary{
		Mora:       []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>", "あ", "い"},
		Vowel:      []string{"<unk>", "<none>", "<pause>", "<bos>", "<eos>", "a", "i"},
		AccentType: []string{"<unk>", "<none>", "heiban"},
	}
	input := prosody.DurationInput{Morae: []prosody.DurationMora{
		{Text: "あ", Vowel: "a", AccentType: "heiban"},
		{Text: "い", Vowel: "i", AccentType: "heiban"},
		{Pause: true},
	}}
	dim := prosody.DurationFeatureDimension(vocabulary)
	net, err := newDurationNet(dim, 4, 3, []int{1, 2}, tensor.CPU, 7)
	if err != nil {
		t.Fatal(err)
	}
	c := config{id: "parity", dilations: []int{1, 2}}
	model, err := exportModel(net, vocabulary, c)
	if err != nil {
		t.Fatal(err)
	}
	features := make([]float32, 1*len(input.Morae)*dim)
	for index := range input.Morae {
		copy(features[index*dim:], prosody.BuildDurationFeatures(vocabulary, input, index))
	}
	var predicted []float32
	autograd.NoGrad(func() {
		x, err := autograd.New(features, []int{1, len(input.Morae), dim}, tensor.CPU, false)
		if err != nil {
			t.Fatal(err)
		}
		defer x.Close()
		output := net.forward(x)
		predicted, err = output.ToHost()
		if err != nil {
			t.Fatal(err)
		}
		output.ReleaseGraph()
	})
	factors := model.Predict(input)
	if len(predicted) != len(factors) {
		t.Fatalf("forward len = %d, runtime len = %d", len(predicted), len(factors))
	}
	limit := math.Log(3)
	var spoken []float64
	for index := range input.Morae {
		value := math.Max(-limit, math.Min(limit, float64(predicted[index])))
		if !input.Morae[index].Pause {
			spoken = append(spoken, value)
		}
	}
	center := medianFloat(spoken)
	for index, value := range predicted {
		// The training GELU uses an erf approximation, so compare with tolerance.
		logit := math.Max(-limit, math.Min(limit, float64(value)))
		if !input.Morae[index].Pause {
			logit -= center
		}
		if math.Abs(math.Log(factors[index])-logit) > 1e-2 {
			t.Fatalf("token %d: runtime=%v training=%v", index, math.Log(factors[index]), logit)
		}
	}
}

func medianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	copyValues := append([]float64(nil), values...)
	for i := 1; i < len(copyValues); i++ {
		for j := i; j > 0 && copyValues[j] < copyValues[j-1]; j-- {
			copyValues[j], copyValues[j-1] = copyValues[j-1], copyValues[j]
		}
	}
	middle := len(copyValues) / 2
	if len(copyValues)%2 == 1 {
		return copyValues[middle]
	}
	return (copyValues[middle-1] + copyValues[middle]) / 2
}
