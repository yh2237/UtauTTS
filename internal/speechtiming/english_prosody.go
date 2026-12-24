package speechtiming

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/yh2237/UtauTTS/internal/modelstore"
)

var DefaultEnglishProsodyFromFile = modelstore.Loader("english-prosody-v5", "prosody", "en", LoadEnglishProsody)

func DefaultEnglishProsody() (*EnglishProsody, error) { return DefaultEnglishProsodyFromFile("") }

const (
	englishHidden    = 64
	englishEmbedding = 24
	englishWordWidth = 8
	englishFeatures  = 31
	englishGRUHidden = 48
	englishHeads     = 4

	englishPitchDeviation = 250.0
	englishPitchLimit     = 750.0
	englishFinalLevel     = -250.0
)

type EnglishToken struct {
	Phone    string
	Role     string
	Stress   int
	Pause    bool
	Word     int
	WordText string
	Function bool
	Question bool
	StartMS  float64
	EndMS    float64
}

type EnglishSentence struct {
	Tokens   []EnglishToken
	Question bool
	Exclaim  bool
}

type EnglishProsody struct {
	phones  map[string]int
	words   map[string]int
	tensors map[string]tensor
	conv    TCN
}

func LoadEnglishProsody(data []byte) (*EnglishProsody, error) {
	tensors, metadata, err := readSafeTensors(data)
	if err != nil {
		return nil, err
	}
	model := &EnglishProsody{phones: map[string]int{}, words: map[string]int{}, tensors: tensors, conv: TCN{hidden: englishHidden}}
	for i, name := range strings.Fields(metadata["phones"]) {
		if _, exists := model.phones[name]; exists {
			return nil, fmt.Errorf("english prosody model: duplicate phone %q", name)
		}
		model.phones[name] = i
	}
	for i, name := range strings.Fields(metadata["words"]) {
		if _, exists := model.words[name]; exists {
			return nil, fmt.Errorf("english prosody model: duplicate word %q", name)
		}
		model.words[name] = i + 2
	}
	shapes := map[string][]int{
		"emb.weight": {len(model.phones), englishEmbedding}, "word.weight": {len(model.words) + 2, englishWordWidth},
		"x_mean": {5}, "x_std": {5},
	}
	linear := func(name string, out, in int) {
		shapes[name+".weight"], shapes[name+".bias"] = []int{out, in}, []int{out}
	}
	norm := func(name string) {
		shapes[name+".weight"], shapes[name+".bias"] = []int{englishHidden}, []int{englishHidden}
	}
	linear("in_proj", englishHidden, 3*englishEmbedding+englishFeatures+englishWordWidth)
	linear("gru_out", englishHidden, 2*englishGRUHidden)
	linear("w_in", englishHidden, 3*englishHidden+8)
	linear("w_fuse", englishHidden, englishHidden)
	linear("f_in", englishHidden, englishHidden+4)
	linear("f_out", 1, englishHidden)
	linear("head.1", 5, englishHidden)
	for _, name := range []string{"in_norm", "mora_norm", "w_norm", "w_out_norm", "cond_norm", "f_norm", "head.0"} {
		norm(name)
	}
	for _, suffix := range []string{"", "_reverse"} {
		shapes["gru.weight_ih_l0"+suffix] = []int{3 * englishGRUHidden, englishHidden}
		shapes["gru.weight_hh_l0"+suffix] = []int{3 * englishGRUHidden, englishGRUHidden}
		shapes["gru.bias_ih_l0"+suffix] = []int{3 * englishGRUHidden}
		shapes["gru.bias_hh_l0"+suffix] = []int{3 * englishGRUHidden}
	}
	for i := range 2 {
		p := fmt.Sprintf("w_enc.layers.%d.", i)
		shapes[p+"self_attn.in_proj_weight"] = []int{3 * englishHidden, englishHidden}
		shapes[p+"self_attn.in_proj_bias"] = []int{3 * englishHidden}
		linear(p+"self_attn.out_proj", englishHidden, englishHidden)
		linear(p+"linear1", 2*englishHidden, englishHidden)
		linear(p+"linear2", englishHidden, 2*englishHidden)
		norm(p + "norm1")
		norm(p + "norm2")
	}
	for i := range 4 {
		p := fmt.Sprintf("blocks.%d.", i)
		norm(p + "norm")
		linear(p+"proj", englishHidden, englishHidden)
		shapes[p+"conv.weight"], shapes[p+"conv.bias"] = []int{englishHidden, englishHidden, 3}, []int{englishHidden}
		p = fmt.Sprintf("f_blocks.%d.", i)
		norm(p + "norm")
		shapes[p+"conv.weight"], shapes[p+"conv.bias"] = []int{englishHidden, englishHidden, 5}, []int{englishHidden}
	}
	for name, shape := range shapes {
		if !slices.Equal(tensors[name].shape, shape) {
			return nil, fmt.Errorf("english prosody model: %s shape %v, want %v", name, tensors[name].shape, shape)
		}
	}
	for _, name := range []string{"<pad>", "<bos>", "<eos>", "<pause>", "<unk>"} {
		if _, ok := model.phones[name]; !ok {
			return nil, fmt.Errorf("english prosody model: missing phone %s", name)
		}
	}
	for name := range shapes {
		if strings.HasSuffix(name, ".conv.weight") {
			tensors[name] = kernelMajor(tensors[name])
		}
	}
	return model, nil
}

type englishInput struct {
	tokens               []EnglishToken
	phone                []int
	features             [][englishFeatures]float32
	word                 []int
	words                []englishWordSpan
	frameToken           []int
	progress             []float32
	yesNo                bool
	nucleus, lastVowel   int
	question, exclaiming bool
}

type englishWordSpan struct {
	start, end      int
	pause, function bool
}

func (m *EnglishProsody) Cents(sentence EnglishSentence) []float64 {
	input := m.encode(sentence)
	if input == nil {
		return nil
	}
	values := m.predict(input)
	speech := make([]float64, 0, len(values))
	for t, value := range values {
		if !input.tokens[input.frameToken[t]].Pause {
			speech = append(speech, value)
		}
	}
	if len(speech) == 0 {
		return values
	}
	center := englishMedian(speech)
	mean, variance := 0.0, 0.0
	for _, value := range speech {
		mean += value / float64(len(speech))
	}
	for _, value := range speech {
		variance += (value - mean) * (value - mean) / float64(len(speech))
	}
	gain := min(1.6, max(1, englishPitchDeviation/math.Max(1, math.Sqrt(variance))))
	for t := range values {
		values[t] = min(englishPitchLimit, max(-englishPitchLimit, (values[t]-center)*gain))
	}
	if !input.yesNo {
		m.lowerEnding(input, values)
	}
	return values
}

func (m *EnglishProsody) lowerEnding(input *englishInput, values []float64) {
	if input.nucleus < 0 || input.lastVowel < 0 {
		return
	}
	nucleus := input.tokens[input.nucleus]
	from := int((nucleus.StartMS + (nucleus.EndMS-nucleus.StartMS)*.5) / 10)
	tail := min(len(values)-1, int(input.tokens[input.lastVowel].StartMS/10))
	if from >= len(values) || tail < 0 {
		return
	}
	tail = max(tail, len(values)-max(1, (len(values)-tail)/3))
	mean := 0.0
	for _, value := range values[tail:] {
		mean += value / float64(len(values)-tail)
	}
	var speech []float64
	for t, value := range values {
		if !input.tokens[input.frameToken[t]].Pause {
			speech = append(speech, value)
		}
	}
	need := englishFinalLevel - (mean - englishMedian(speech))
	if need >= 0 {
		return
	}
	span := float64(max(1, len(values)-from-1))
	for t := from; t < len(values); t++ {
		values[t] += need * .5 * (1 - math.Cos(math.Pi*float64(t-from)/span))
	}
}

func englishMedian(values []float64) float64 {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}

func (m *EnglishProsody) phoneID(token EnglishToken) int {
	name := token.Phone
	if token.Pause {
		name = "<pause>"
	}
	if id, ok := m.phones[name]; ok {
		return id
	}
	return m.phones["<unk>"]
}

func (m *EnglishProsody) encode(sentence EnglishSentence) *englishInput {
	tokens := sentence.Tokens
	for len(tokens) > 0 && tokens[len(tokens)-1].Pause {
		tokens = tokens[:len(tokens)-1]
	}
	n := len(tokens)
	if n == 0 {
		return nil
	}
	in := &englishInput{tokens: tokens, phone: make([]int, n), features: make([][englishFeatures]float32, n), word: make([]int, n), nucleus: -1, lastVowel: -1, question: sentence.Question, exclaiming: sentence.Exclaim}
	for i, token := range tokens {
		in.phone[i] = m.phoneID(token)
		if last := len(in.words) - 1; token.Pause || last < 0 || in.words[last].pause || tokens[i-1].Word != token.Word {
			in.words = append(in.words, englishWordSpan{start: i, end: i + 1, pause: token.Pause, function: token.Function})
		} else {
			in.words[last].end = i + 1
		}
		in.word[i] = len(in.words) - 1
	}
	for i, token := range tokens {
		word := in.words[in.word[i]]
		vowel := token.Role == "nucleus" && !token.Pause
		if vowel {
			in.lastVowel = i
		}
		f := &in.features[i]
		set := func(index int, value bool) {
			if value {
				f[index] = 1
			}
		}
		set(0, vowel)
		set(1, token.Pause)
		if !token.Pause {
			set(2, token.Role == "onset")
			set(3, vowel)
			set(4, token.Role == "coda")
			set(9, token.Stress == 0)
			set(10, token.Stress == 1)
			set(11, token.Stress == 2)
			set(12, token.Function)
		}
		switch token.Phone {
		case "p", "t", "k", "f", "th", "s", "sh", "ch", "hh":
			f[5] = 1
		case "b", "d", "g", "v", "dh", "z", "zh", "jh":
			f[6] = 1
		case "aa", "ae", "ao", "aw", "ay", "er", "ey", "iy", "ow", "oy", "uw":
			f[7] = 1
		case "ah", "ax", "ih":
			f[8] = 1
		}
		set(13, i == word.start)
		set(14, i == word.end-1)
		f[15] = float32(i-word.start) / float32(max(1, word.end-word.start-1))
		f[16] = float32(i) / float32(max(1, n-1))
		f[17] = float32(n-1-i) / float32(max(1, n-1))
		set(18, i+1 < n && tokens[i+1].Pause)
		set(19, in.word[i] == len(in.words)-1)
		set(20, sentence.Question)
		set(21, sentence.Exclaim)
	}
	for start := 0; start < n; {
		if tokens[start].Pause {
			start++
			continue
		}
		end := start
		for end < n && !tokens[end].Pause {
			end++
		}
		m.encodePhrase(in, start, end)
		start = end
	}

	total := tokens[n-1].EndMS
	frames := max(1, int(math.RoundToEven(total/10)))
	in.frameToken, in.progress = make([]int, frames), make([]float32, frames)
	current := 0
	for t := range frames {
		time := float64(t)*10 + 5
		for current+1 < n && time >= tokens[current].EndMS {
			current++
		}
		start := tokens[current].StartMS
		end := math.Max(start+1, tokens[current].EndMS)
		in.frameToken[t] = current
		in.progress[t] = float32(min(1, max(0, (time-start)/(end-start))))
	}
	return in
}

func (m *EnglishProsody) encodePhrase(in *englishInput, start, end int) {
	tokens := in.tokens
	wh := false
	if in.question {
		for i := start; i < min(end, start+4); i++ {
			wh = wh || tokens[i].Question
		}
	}
	accented := make([]bool, end-start)
	nucleus, vowel := -1, -1
	for i := start; i < end; i++ {
		if tokens[i].Role != "nucleus" {
			continue
		}
		vowel = i
		if tokens[i].Stress == 1 && (!tokens[i].Function || tokens[i].Question) {
			accented[i-start], nucleus = true, i
		}
	}
	if nucleus < 0 && vowel >= 0 {
		accented[vowel-start], nucleus = true, vowel
	}
	if nucleus < 0 {
		nucleus = end - 1
	}
	final := end == len(tokens)
	if final {
		in.yesNo = in.question && !wh
	}
	in.nucleus = nucleus
	for i := start; i < end; i++ {
		f := in.features[i][22:]
		for index, value := range []bool{in.question && final && !wh, in.question && final && wh, final, false, false, i == nucleus, i > nucleus, accented[i-start]} {
			if value {
				f[index] = 1
			}
		}
		f[3] = float32(i-start) / float32(max(1, end-start-1))
		f[4] = float32(end-1-i) / float32(max(1, end-start-1))
		f[8] = float32(min(end-1-i, 12)) / 12
	}
}

func (m *EnglishProsody) linear(name string, x []float32, rows int) []float32 {
	w := m.tensors[name+".weight"]
	return pointwise(x, rows, w.shape[1], w.data, m.tensors[name+".bias"].data, w.shape[0])
}

func (m *EnglishProsody) norm(name string, x []float32) {
	gamma, beta := m.tensors[name+".weight"].data, m.tensors[name+".bias"].data
	for start := 0; start < len(x); start += englishHidden {
		layerNorm(x[start:start+englishHidden], gamma, beta)
	}
}

func applyGELU(x []float32) {
	for i, value := range x {
		x[i] = gelu(value)
	}
}

func addTo(x, y []float32) {
	for i, value := range y {
		x[i] += value
	}
}

func (m *EnglishProsody) predict(in *englishInput) []float64 {
	n, frames, h := len(in.tokens), len(in.frameToken), englishHidden
	condition := m.condition(in)

	state := slices.Clone(condition)
	for i, dilation := range []int{1, 2, 4, 1} {
		p := fmt.Sprintf("blocks.%d.", i)
		x := slices.Clone(state)
		m.norm(p+"norm", x)
		applyGELU(x)
		y := make([]float32, len(x))
		m.conv.dilatedConv(x, y, n, m.tensors[p+"conv.weight"], m.tensors[p+"conv.bias"], 3, dilation)
		applyGELU(y)
		addTo(state, m.linear(p+"proj", y, n))
	}
	m.norm("head.0", state)
	shape := m.linear("head.1", state, n)
	mean, deviation := m.tensors["x_mean"].data, m.tensors["x_std"].data
	curve := make([]float32, frames)
	for t, token := range in.frameToken {
		s := 2*in.progress[t] - 1
		for k, basis := range [3]float32{1, s, 1.5*s*s - .5} {
			curve[t] += (shape[token*5+k]*deviation[k] + mean[k]) * basis
		}
	}
	curve = smoothTokenBoundaries(curve, in.frameToken)

	width := h + 4
	x := make([]float32, frames*width)
	for t, token := range in.frameToken {
		row := x[t*width : (t+1)*width]
		copy(row, condition[token*h:(token+1)*h])
		position := float32(0)
		if frames > 1 {
			position = float32(t) / float32(frames-1)
		}
		row[h], row[h+1], row[h+2], row[h+3] = curve[t], in.progress[t], position, 1-position
	}
	state = m.linear("f_in", x, frames)
	m.norm("f_norm", state)
	applyGELU(state)
	y := make([]float32, len(state))
	for i, dilation := range []int{1, 2, 4, 8} {
		p := fmt.Sprintf("f_blocks.%d.", i)
		m.conv.dilatedConv(state, y, frames, m.tensors[p+"conv.weight"], m.tensors[p+"conv.bias"], 5, dilation)
		m.norm(p+"norm", y)
		applyGELU(y)
		addTo(state, y)
	}
	residual := m.linear("f_out", state, frames)
	result := make([]float64, frames)
	for t := range result {
		result[t] = float64(curve[t]+residual[t]) * 100
	}
	return result
}

func smoothTokenBoundaries(curve []float32, tokens []int) []float32 {
	if len(curve) < 3 {
		return curve
	}
	result := slices.Clone(curve)
	last := len(curve) - 1
	for t := range curve {
		if (t > 0 && tokens[t] != tokens[t-1]) || (t < last && tokens[t] != tokens[t+1]) {
			result[t] = .2*curve[max(0, t-1)] + .6*curve[t] + .2*curve[min(last, t+1)]
		}
	}
	return result
}

func (m *EnglishProsody) condition(in *englishInput) []float32 {
	n, h := len(in.tokens), englishHidden
	width := 3*englishEmbedding + englishFeatures + englishWordWidth
	x := make([]float32, n*width)
	embed := func(id int) []float32 {
		return m.tensors["emb.weight"].data[id*englishEmbedding : (id+1)*englishEmbedding]
	}
	for i, token := range in.tokens {
		previous, next := m.phones["<bos>"], m.phones["<eos>"]
		if i > 0 {
			previous = in.phone[i-1]
		}
		if i+1 < n {
			next = in.phone[i+1]
		}
		row := x[i*width : (i+1)*width]
		copy(row, embed(in.phone[i]))
		copy(row[englishEmbedding:], embed(previous))
		copy(row[2*englishEmbedding:], embed(next))
		copy(row[3*englishEmbedding:], in.features[i][:])
		if !token.Pause && token.WordText != "" {
			word, ok := m.words[token.WordText]
			if !ok {
				word = 1
			}
			copy(row[3*englishEmbedding+englishFeatures:], m.tensors["word.weight"].data[word*englishWordWidth:(word+1)*englishWordWidth])
		}
	}
	state := m.linear("in_proj", x, n)
	m.norm("in_norm", state)
	applyGELU(state)
	addTo(state, m.linear("gru_out", m.gru(state, n), n))
	m.norm("mora_norm", state)

	words := len(in.words)
	width = 3*h + 8
	x = make([]float32, words*width)
	for w, span := range in.words {
		row := x[w*width : (w+1)*width]
		for i := span.start; i < span.end; i++ {
			for c := range h {
				row[c] += state[i*h+c] / float32(span.end-span.start)
			}
		}
		copy(row[h:], state[span.start*h:(span.start+1)*h])
		copy(row[2*h:], state[(span.end-1)*h:span.end*h])
		meta := row[3*h:]
		set := func(index int, value bool) {
			if value {
				meta[index] = 1
			}
		}
		set(0, span.pause)
		set(1, span.function && !span.pause)
		meta[2] = float32(w) / float32(max(1, words-1))
		meta[3] = float32(words-1-w) / float32(max(1, words-1))
		meta[4] = float32(math.Log(1+float64(span.end-span.start)) / 2.5)
		set(5, w+1 < words && in.words[w+1].pause)
		set(6, in.question)
		set(7, w == words-1)
	}
	phrase := m.linear("w_in", x, words)
	m.norm("w_norm", phrase)
	applyGELU(phrase)
	for i := range 2 {
		m.attentionLayer(fmt.Sprintf("w_enc.layers.%d.", i), phrase, words)
	}
	m.norm("w_out_norm", phrase)
	fused := m.linear("w_fuse", phrase, words)
	for i, w := range in.word {
		addTo(state[i*h:(i+1)*h], fused[w*h:(w+1)*h])
	}
	m.norm("cond_norm", state)
	return state
}

func (m *EnglishProsody) gru(x []float32, n int) []float32 {
	const h = englishGRUHidden
	out := make([]float32, n*2*h)
	gates := make([]float32, 3*h)
	for direction, suffix := range []string{"", "_reverse"} {
		input := pointwise(x, n, englishHidden, m.tensors["gru.weight_ih_l0"+suffix].data, m.tensors["gru.bias_ih_l0"+suffix].data, 3*h)
		weight, bias := m.tensors["gru.weight_hh_l0"+suffix].data, m.tensors["gru.bias_hh_l0"+suffix].data
		state := make([]float32, h)
		for step := range n {
			i := step
			if direction == 1 {
				i = n - 1 - step
			}
			pointwiseInto(gates, state, 1, h, weight, bias, 3*h)
			row := input[i*3*h : (i+1)*3*h]
			for c := range h {
				reset := sigmoid(row[c] + gates[c])
				update := sigmoid(row[h+c] + gates[h+c])
				candidate := float32(math.Tanh(float64(row[2*h+c] + reset*gates[2*h+c])))
				state[c] = (1-update)*candidate + update*state[c]
			}
			copy(out[(i*2+direction)*h:], state)
		}
	}
	return out
}

func sigmoid(value float32) float32 { return float32(1 / (1 + math.Exp(-float64(value)))) }

func (m *EnglishProsody) attentionLayer(prefix string, state []float32, n int) {
	const h, width = englishHidden, englishHidden / englishHeads
	x := slices.Clone(state)
	m.norm(prefix+"norm1", x)
	qkv := pointwise(x, n, h, m.tensors[prefix+"self_attn.in_proj_weight"].data, m.tensors[prefix+"self_attn.in_proj_bias"].data, 3*h)
	mixed := make([]float32, n*h)
	scores := make([]float64, n)
	for head := range englishHeads {
		for i := range n {
			query := qkv[i*3*h+head*width:][:width]
			largest := math.Inf(-1)
			for j := range n {
				key := qkv[j*3*h+h+head*width:][:width]
				sum := 0.0
				for c, value := range query {
					sum += float64(value) * float64(key[c])
				}
				scores[j] = sum / math.Sqrt(width)
				largest = math.Max(largest, scores[j])
			}
			total := 0.0
			for j := range scores {
				scores[j] = math.Exp(scores[j] - largest)
				total += scores[j]
			}
			row := mixed[i*h+head*width:][:width]
			for j, score := range scores {
				value := qkv[j*3*h+2*h+head*width:][:width]
				weight := float32(score / total)
				for c := range row {
					row[c] += weight * value[c]
				}
			}
		}
	}
	addTo(state, m.linear(prefix+"self_attn.out_proj", mixed, n))
	x = slices.Clone(state)
	m.norm(prefix+"norm2", x)
	x = m.linear(prefix+"linear1", x, n)
	applyGELU(x)
	addTo(state, m.linear(prefix+"linear2", x, n))
}
