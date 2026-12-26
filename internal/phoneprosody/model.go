package phoneprosody

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/modelstore"
	"github.com/yh2237/UtauTTS/internal/nn"
	"github.com/yh2237/UtauTTS/internal/safetensors"
)

var (
	EnglishFromFile    = modelstore.Loader("english-prosody-v6", "prosody", "en", load)
	ChineseFromFile    = modelstore.Loader("chinese-prosody-v1", "prosody", "zh", load)
	SpanishFromFile    = modelstore.Loader("spanish-prosody-v1", "prosody", "es", load)
	PortugueseFromFile = modelstore.Loader("portuguese-prosody-v1", "prosody", "pt", load)
)

func English() (*Model, error) { return EnglishFromFile("") }

func Supports(language string) bool {
	switch linguistics.NormalizeLanguage(language) {
	case linguistics.LanguageEnglish, linguistics.LanguageChinese, linguistics.LanguageSpanish, linguistics.LanguagePortuguese:
		return true
	}
	return false
}

const (
	FrameMS = 10.0

	width         = 64
	pauseFeatures = 24
	pitchFeatures = pauseFeatures + 3

	referencePhoneMS = 80.0
	referencePauseMS = 200.0
	unspokenPauseMS  = 45.0

	defaultPitchDeviation = 250.0
	defaultPitchLimit     = 750.0
	maxPitchGain          = 2.0
)

type Phone struct {
	Symbol         string
	Role           string
	Stress         int
	Word           int
	Function       bool
	Interrogative  bool
	Pause          bool
	Mark           string
	StartMS, EndMS float64
}

func (p Phone) lengthMS() float64 { return p.EndMS - p.StartMS }

type Sentence struct {
	Phones   []Phone
	Question bool
	Exclaim  bool
}

type Model struct {
	ID                     string
	pause, duration, pitch encoder
	pauseOutput            head
	durationOutput         head
	frameInput             nn.Linear
	frameBlocks            []nn.Block
	pitchOutput            head

	predictsPauses             bool
	pitchDeviation, pitchLimit float64
}

type encoder struct {
	symbols   map[string]int
	embedding []float32
	input     nn.Linear
	blocks    []nn.Block
}

type head struct {
	norm   nn.LayerNorm
	output nn.Linear
}

func load(data []byte) (*Model, error) {
	tensors, metadata, err := safetensors.Read(data)
	if err != nil {
		return nil, err
	}
	symbols := map[string]int{}
	for i, symbol := range strings.Fields(metadata["phones"]) {
		symbols[symbol] = i
	}
	w := nn.NewWeights(tensors)
	encoder := func(name string, features int) encoder {
		return encoder{
			symbols:   symbols,
			embedding: w.Values(name+".phone.weight", len(symbols), width),
			input:     w.Linear(name+".input", width, features),
			blocks:    w.Blocks(name+".blocks", width, 5, 1, 1, 2, 4, 8),
		}
	}
	head := func(name string, outputs int) head {
		return head{norm: w.LayerNorm(name+".norm", width), output: w.Linear(name+".output", outputs, width)}
	}
	model := &Model{
		ID:             metadata["id"],
		duration:       encoder("duration", pauseFeatures),
		pitch:          encoder("pitch", pitchFeatures),
		durationOutput: head("duration", 1),
		frameInput:     w.Linear("pitch.frame_input", width, nn.SpanFeatures),
		frameBlocks:    w.Blocks("pitch.frame_blocks", width, 9, 1, 2, 4, 8, 1, 2),
		pitchOutput:    head("pitch", 1),
	}
	if _, model.predictsPauses = tensors["pause.phone.weight"]; model.predictsPauses {
		model.pause, model.pauseOutput = encoder("pause", pauseFeatures), head("pause", 2)
	}
	if err := errors.Join(
		numberField(metadata, "pitch_deviation", defaultPitchDeviation, &model.pitchDeviation),
		numberField(metadata, "pitch_limit", defaultPitchLimit, &model.pitchLimit),
		w.Err(),
	); err != nil {
		return nil, fmt.Errorf("phone prosody model: %w", err)
	}
	return model, nil
}

func numberField(metadata map[string]string, name string, fallback float64, value *float64) (err error) {
	*value = fallback
	if text := metadata[name]; text != "" {
		if *value, err = strconv.ParseFloat(text, 64); err != nil {
			return fmt.Errorf("invalid %s: %w", name, err)
		}
	}
	return nil
}

func (e encoder) apply(phones []Phone, features []float32) []float32 {
	state := e.input.Apply(features)
	for i, phone := range phones {
		id, ok := e.symbols[phone.Symbol]
		if phone.Pause {
			id = e.symbols["<pause>"]
		} else if !ok {
			id = e.symbols["<unk>"]
		}
		nn.Add(state[i*width:(i+1)*width], e.embedding[id*width:(id+1)*width])
	}
	for _, block := range e.blocks {
		block.Apply(state)
	}
	return state
}

func (h head) apply(state []float32) []float32 {
	h.norm.Apply(state)
	return h.output.Apply(state)
}

func (m *Model) LengthsMS(sentence Sentence) []float64 {
	lengths := make([]float64, len(sentence.Phones))
	if len(lengths) == 0 {
		return lengths
	}
	sentence.Phones = slices.Clone(sentence.Phones)
	if m.predictsPauses {
		m.fillPauses(sentence)
	}
	output := m.durationOutput.apply(m.duration.apply(sentence.Phones, sentence.features(true)))
	for i, phone := range sentence.Phones {
		lengths[i] = phone.lengthMS()
		if !phone.Pause {
			lengths[i] = referencePhoneMS * math.Exp(float64(output[i]))
		}
	}
	return lengths
}

func (m *Model) fillPauses(sentence Sentence) {
	pauses := m.pauseOutput.apply(m.pause.apply(sentence.Phones, sentence.features(false)))
	for i := 1; i < len(sentence.Phones); i++ {
		phone := &sentence.Phones[i]
		if !phone.Pause {
			continue
		}
		phone.StartMS, phone.EndMS = 0, unspokenPauseMS
		if score, length := pauses[(i-1)*2], pauses[(i-1)*2+1]; score > 0 || phone.Mark == "" {
			phone.EndMS = max(unspokenPauseMS, referencePauseMS*math.Exp(float64(length)))
		}
	}
}

func (m *Model) Cents(sentence Sentence) []float64 {
	cents := m.contour(sentence)
	var speech []float64
	for _, phone := range sentence.Phones {
		if !phone.Pause {
			first, last := int(phone.StartMS/FrameMS), int(phone.EndMS/FrameMS)
			speech = append(speech, cents[min(max(0, first), len(cents)):min(max(0, last), len(cents))]...)
		}
	}
	if len(speech) == 0 {
		return cents
	}
	mean, variance := 0.0, 0.0
	for _, v := range speech {
		mean += v / float64(len(speech))
	}
	for _, v := range speech {
		variance += (v - mean) * (v - mean) / float64(len(speech))
	}
	slices.Sort(speech)
	center, gain := speech[len(speech)/2], min(maxPitchGain, max(1, m.pitchDeviation/math.Sqrt(max(1, variance))))
	for i, v := range cents {
		cents[i] = min(m.pitchLimit, max(-m.pitchLimit, (v-center)*gain))
	}
	return cents
}
func (m *Model) contour(sentence Sentence) []float64 {
	phones := sentence.Phones
	if len(phones) == 0 {
		return nil
	}
	logLength := func(i int) float32 {
		if i < 0 || i >= len(phones) {
			return 0
		}
		return float32(math.Log(max(10, phones[i].lengthMS()) / referencePhoneMS))
	}
	features, base := make([]float32, 0, len(phones)*pitchFeatures), sentence.features(true)
	for i := range phones {
		features = append(features, base[i*pauseFeatures:(i+1)*pauseFeatures]...)
		features = append(features, logLength(i), logLength(i-1), logLength(i+1))
	}
	context := m.pitch.apply(phones, features)

	frames := max(1, int(math.RoundToEven(phones[len(phones)-1].EndMS/FrameMS)))
	inputs, at := make([]float32, 0, frames*nn.SpanFeatures), make([]int, frames)
	current := 0
	for frame := range at {
		ms := (float64(frame) + 0.5) * FrameMS
		for current+1 < len(phones) && phones[current+1].StartMS <= ms {
			current++
		}
		at[frame] = current
		span := nn.SpanPosition(phones[current].StartMS, phones[current].EndMS, ms)
		inputs = append(inputs, span[:]...)
	}
	state := m.frameInput.Apply(inputs)
	for frame, i := range at {
		nn.Add(state[frame*width:(frame+1)*width], context[i*width:(i+1)*width])
	}
	for _, block := range m.frameBlocks {
		block.Apply(state)
	}
	output := m.pitchOutput.apply(state)
	cents := make([]float64, frames)
	for frame, value := range output {
		cents[frame] = float64(value) * 100
	}
	return cents
}
