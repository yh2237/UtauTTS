// speechtimingは学習した読み上げに合わせて時間配分を調整する。
// 予測した包絡は出力せず、原音の包絡を時間方向だけ伸縮する。
package speechtiming

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

type Predictor interface {
	// 音素IDはこの配列の添字。
	Phones() []string
	// idsは現在・前・次の音素。contは音素内位置・対数長・相対対数F0・有声フラグ。
	Predict(ids [][3]int, cont [][4]float32) ([][]float32, error)
	Mels() int
}

//go:embed speech-timing-target-v1.safetensors
var embeddedTarget []byte

type modelCache struct {
	once  sync.Once
	model *TCN
	err   error
}

func (c *modelCache) load(data []byte) (*TCN, error) {
	c.once.Do(func() { c.model, c.err = LoadTCN(data) })
	return c.model, c.err
}

var (
	japaneseTarget modelCache
)

func DefaultTarget() (*TCN, error) { return japaneseTarget.load(embeddedTarget) }

type tensor struct {
	shape []int
	data  []float32
}

func readSafeTensors(data []byte) (map[string]tensor, map[string]string, error) {
	if len(data) < 8 {
		return nil, nil, fmt.Errorf("safetensors: short file")
	}
	size := binary.LittleEndian.Uint64(data[:8])
	if size > uint64(len(data)-8) {
		return nil, nil, fmt.Errorf("safetensors: header size %d", size)
	}
	var header map[string]json.RawMessage
	if err := json.Unmarshal(data[8:8+size], &header); err != nil {
		return nil, nil, fmt.Errorf("safetensors: %w", err)
	}
	body := data[8+size:]
	tensors := make(map[string]tensor, len(header))
	metadata := map[string]string{}
	for name, raw := range header {
		if name == "__metadata__" {
			if err := json.Unmarshal(raw, &metadata); err != nil {
				return nil, nil, fmt.Errorf("safetensors metadata: %w", err)
			}
			continue
		}
		var entry struct {
			DType   string   `json:"dtype"`
			Shape   []int    `json:"shape"`
			Offsets [2]int64 `json:"data_offsets"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, nil, fmt.Errorf("safetensors %s: %w", name, err)
		}
		if entry.DType != "F32" {
			return nil, nil, fmt.Errorf("safetensors %s: dtype %s", name, entry.DType)
		}
		count := 1
		for _, dim := range entry.Shape {
			if dim <= 0 || count > math.MaxInt/dim {
				return nil, nil, fmt.Errorf("safetensors %s: invalid shape %v", name, entry.Shape)
			}
			count *= dim
		}
		if count > math.MaxInt/4 {
			return nil, nil, fmt.Errorf("safetensors %s: shape overflow", name)
		}
		start, end := entry.Offsets[0], entry.Offsets[1]
		if start < 0 || end < start || end > int64(len(body)) || end-start != int64(count)*4 {
			return nil, nil, fmt.Errorf("safetensors %s: bad offsets", name)
		}
		values := make([]float32, count)
		for i := range values {
			values[i] = math.Float32frombits(binary.LittleEndian.Uint32(body[start+int64(i)*4:]))
		}
		tensors[name] = tensor{shape: entry.Shape, data: values}
	}
	return tensors, metadata, nil
}

type TCN struct {
	phones    []string
	embedDim  int
	hidden    int
	mels      int
	kernel    int
	dilations []int
	embed     tensor
	inW, inB  tensor
	blockW    []tensor
	blockB    []tensor
	normG     []tensor
	normB     []tensor
	outW      tensor
	outB      tensor

	hasF0     bool
	f0Context int
	// f0Positionは文内の位置の特徴（5次元）をF0入力の末尾に持つ。
	f0Position     bool
	f0Kernel       int
	f0Dilations    []int
	f0Scale        float64
	f0InW          tensor
	f0InB          tensor
	f0BlockW       []tensor
	f0BlockB       []tensor
	f0NormG        []tensor
	f0NormB        []tensor
	f0OutW         tensor
	f0OutB         tensor
	posVocab       []string
	posGroup1Vocab []string

	hasEnergy bool
	energyW   tensor
	energyB   tensor
}

func LoadTCN(data []byte) (*TCN, error) {
	tensors, metadata, err := readSafeTensors(data)
	if err != nil {
		return nil, err
	}
	get := func(name string, dims int) (tensor, error) {
		value, ok := tensors[name]
		if !ok || len(value.shape) != dims {
			return tensor{}, fmt.Errorf("speech timing model: missing %s", name)
		}
		return value, nil
	}
	model := &TCN{phones: strings.Split(metadata["phones"], " ")}
	kernel, err := strconv.Atoi(metadata["kernel"])
	if err != nil || kernel <= 0 || kernel%2 == 0 {
		return nil, fmt.Errorf("speech timing model: kernel %q", metadata["kernel"])
	}
	model.kernel = kernel
	for field := range strings.FieldsSeq(metadata["dilations"]) {
		value, err := strconv.Atoi(field)
		if err != nil || value <= 0 {
			return nil, fmt.Errorf("speech timing model: dilation %q", field)
		}
		model.dilations = append(model.dilations, value)
	}
	if model.embed, err = get("phone.weight", 2); err != nil {
		return nil, err
	}
	model.embedDim = model.embed.shape[1]
	if model.embed.shape[0] != len(model.phones) {
		return nil, fmt.Errorf("speech timing model: %d phones for %d embeddings", len(model.phones), model.embed.shape[0])
	}
	if model.inW, err = get("inp.weight", 3); err != nil {
		return nil, err
	}
	if model.inB, err = get("inp.bias", 1); err != nil {
		return nil, err
	}
	model.hidden = model.inW.shape[0]
	if model.inW.shape[1] != 3*model.embedDim+4 || model.inW.shape[2] != 1 {
		return nil, fmt.Errorf("speech timing model: input shape %v", model.inW.shape)
	}
	if model.inB.shape[0] != model.hidden {
		return nil, fmt.Errorf("speech timing model: input bias shape %v", model.inB.shape)
	}
	for index := range model.dilations {
		w, err := get(fmt.Sprintf("blocks.%d.weight", index), 3)
		if err != nil {
			return nil, err
		}
		if w.shape[0] != model.hidden || w.shape[1] != model.hidden || w.shape[2] != kernel {
			return nil, fmt.Errorf("speech timing model: block %d shape %v", index, w.shape)
		}
		b, err := get(fmt.Sprintf("blocks.%d.bias", index), 1)
		if err != nil {
			return nil, err
		}
		if b.shape[0] != model.hidden {
			return nil, fmt.Errorf("speech timing model: block %d bias shape %v", index, b.shape)
		}
		g, err := get(fmt.Sprintf("norms.%d.weight", index), 1)
		if err != nil {
			return nil, err
		}
		if g.shape[0] != model.hidden {
			return nil, fmt.Errorf("speech timing model: norm %d weight shape %v", index, g.shape)
		}
		nb, err := get(fmt.Sprintf("norms.%d.bias", index), 1)
		if err != nil {
			return nil, err
		}
		if nb.shape[0] != model.hidden {
			return nil, fmt.Errorf("speech timing model: norm %d bias shape %v", index, nb.shape)
		}
		model.blockW, model.blockB = append(model.blockW, kernelMajor(w)), append(model.blockB, b)
		model.normG, model.normB = append(model.normG, g), append(model.normB, nb)
	}
	if model.outW, err = get("out.weight", 3); err != nil {
		return nil, err
	}
	if model.outB, err = get("out.bias", 1); err != nil {
		return nil, err
	}
	if model.outW.shape[1] != model.hidden || model.outW.shape[2] != 1 {
		return nil, fmt.Errorf("speech timing model: output shape %v", model.outW.shape)
	}
	model.mels = model.outW.shape[0]
	if model.outB.shape[0] != model.mels {
		return nil, fmt.Errorf("speech timing model: output bias shape %v", model.outB.shape)
	}
	if metadata["f0"] == "1" {
		if err := model.loadF0Head(metadata, get, kernel); err != nil {
			return nil, err
		}
	}
	if metadata["energy"] == "1" {
		if !model.hasF0 {
			return nil, fmt.Errorf("speech timing model: energy head without f0 head")
		}
		model.hasEnergy = true
		if model.energyW, err = get("energy_out.weight", 3); err != nil {
			return nil, err
		}
		if model.energyB, err = get("energy_out.bias", 1); err != nil {
			return nil, err
		}
		if model.energyW.shape[0] != 1 || model.energyW.shape[1] != model.hidden || model.energyW.shape[2] != 1 {
			return nil, fmt.Errorf("speech timing model: energy output shape %v", model.energyW.shape)
		}
		if model.energyB.shape[0] != 1 {
			return nil, fmt.Errorf("speech timing model: energy output bias shape %v", model.energyB.shape)
		}
	}
	return model, nil
}

// loadF0HeadはF0入力を持たないF0ブランチを読む。
func (m *TCN) loadF0Head(metadata map[string]string, get func(string, int) (tensor, error), kernel int) error {
	m.hasF0 = true
	context, err := strconv.Atoi(metadata["f0_context"])
	if err != nil || context < 1 {
		return fmt.Errorf("speech timing model: f0 context %q", metadata["f0_context"])
	}
	m.f0Context = context
	if value := metadata["f0_scale"]; value != "" {
		scale, err := strconv.ParseFloat(value, 64)
		if err != nil || scale <= 0 {
			return fmt.Errorf("speech timing model: f0 scale %q", value)
		}
		m.f0Scale = scale
	}
	if value := metadata["f0_pos"]; value != "" {
		m.posVocab = strings.Fields(value)
	}
	if value := metadata["f0_pos_group1"]; value != "" {
		m.posGroup1Vocab = strings.Fields(value)
	}
	m.f0Position = metadata["f0_position"] == "1"
	expected := 2 + 12 + len(m.posVocab) + 1 + len(m.posGroup1Vocab) + 1
	if m.f0Position {
		expected += PositionFeatures
	}
	if context != expected {
		return fmt.Errorf("speech timing model: f0 context %d for %d pos and %d pos_group1", context, len(m.posVocab), len(m.posGroup1Vocab))
	}
	m.f0Kernel = kernel
	if value := metadata["f0_kernel"]; value != "" {
		if m.f0Kernel, err = strconv.Atoi(value); err != nil || m.f0Kernel <= 0 || m.f0Kernel%2 == 0 {
			return fmt.Errorf("speech timing model: f0 kernel %q", value)
		}
	}
	for field := range strings.FieldsSeq(metadata["f0_dilations"]) {
		value, err := strconv.Atoi(field)
		if err != nil || value <= 0 {
			return fmt.Errorf("speech timing model: f0 dilation %q", field)
		}
		m.f0Dilations = append(m.f0Dilations, value)
	}
	if len(m.f0Dilations) == 0 {
		m.f0Dilations = append([]int(nil), m.dilations...)
	}
	if m.f0InW, err = get("f0_inp.weight", 3); err != nil {
		return err
	}
	if m.f0InB, err = get("f0_inp.bias", 1); err != nil {
		return err
	}
	if m.f0InW.shape[0] != m.hidden || m.f0InW.shape[1] != 3*m.embedDim+context || m.f0InW.shape[2] != 1 {
		return fmt.Errorf("speech timing model: f0 input shape %v", m.f0InW.shape)
	}
	if m.f0InB.shape[0] != m.hidden {
		return fmt.Errorf("speech timing model: f0 input bias shape %v", m.f0InB.shape)
	}
	for index := range m.f0Dilations {
		w, err := get(fmt.Sprintf("f0_blocks.%d.weight", index), 3)
		if err != nil {
			return err
		}
		if w.shape[0] != m.hidden || w.shape[1] != m.hidden || w.shape[2] != m.f0Kernel {
			return fmt.Errorf("speech timing model: f0 block %d shape %v", index, w.shape)
		}
		b, err := get(fmt.Sprintf("f0_blocks.%d.bias", index), 1)
		if err != nil {
			return err
		}
		if b.shape[0] != m.hidden {
			return fmt.Errorf("speech timing model: f0 block %d bias shape %v", index, b.shape)
		}
		g, err := get(fmt.Sprintf("f0_norms.%d.weight", index), 1)
		if err != nil {
			return err
		}
		if g.shape[0] != m.hidden {
			return fmt.Errorf("speech timing model: f0 norm %d weight shape %v", index, g.shape)
		}
		nb, err := get(fmt.Sprintf("f0_norms.%d.bias", index), 1)
		if err != nil {
			return err
		}
		if nb.shape[0] != m.hidden {
			return fmt.Errorf("speech timing model: f0 norm %d bias shape %v", index, nb.shape)
		}
		m.f0BlockW, m.f0BlockB = append(m.f0BlockW, kernelMajor(w)), append(m.f0BlockB, b)
		m.f0NormG, m.f0NormB = append(m.f0NormG, g), append(m.f0NormB, nb)
	}
	if m.f0OutW, err = get("f0_out.weight", 3); err != nil {
		return err
	}
	if m.f0OutB, err = get("f0_out.bias", 1); err != nil {
		return err
	}
	if m.f0OutW.shape[0] != 1 || m.f0OutW.shape[1] != m.hidden || m.f0OutW.shape[2] != 1 {
		return fmt.Errorf("speech timing model: f0 output shape %v", m.f0OutW.shape)
	}
	if m.f0OutB.shape[0] != 1 {
		return fmt.Errorf("speech timing model: f0 output bias shape %v", m.f0OutB.shape)
	}
	return nil
}

func (m *TCN) Phones() []string { return append([]string(nil), m.phones...) }
func (m *TCN) Mels() int        { return m.mels }

func (m *TCN) HasF0Head() bool { return m.hasF0 }

func (m *TCN) HasEnergyHead() bool { return m.hasEnergy }

// F0ContextはF0ブランチの連続入力幅。
func (m *TCN) F0Context() int { return m.f0Context }

// PositionFeaturesは文内の位置の特徴の次元（学習ツールのf0PositionFeaturesと同じ）。
const PositionFeatures = 5

func (m *TCN) F0Position() bool { return m.f0Position }

// F0ScaleはF0出力1単位あたりのcent。0は自然スケール（log/0.3）。
func (m *TCN) F0Scale() float64 { return m.f0Scale }

// PosVocabはF0ブランチのPOS語彙（末尾のotherは含まない）。
func (m *TCN) PosVocab() []string { return append([]string(nil), m.posVocab...) }

// PosGroup1VocabはF0ブランチのpos_group1語彙（末尾のotherは含まない）。
func (m *TCN) PosGroup1Vocab() []string { return append([]string(nil), m.posGroup1Vocab...) }

func (m *TCN) Predict(ids [][3]int, cont [][4]float32) ([][]float32, error) {
	frames := len(ids)
	if len(cont) != frames {
		return nil, fmt.Errorf("speech timing model: %d ids for %d inputs", frames, len(cont))
	}
	if frames == 0 {
		return nil, nil
	}
	inputs := 3*m.embedDim + 4
	x := make([]float32, frames*inputs)
	for t := range frames {
		row := x[t*inputs : (t+1)*inputs]
		for slot, id := range ids[t] {
			if id < 0 || id >= len(m.phones) {
				return nil, fmt.Errorf("speech timing model: phone id %d", id)
			}
			copy(row[slot*m.embedDim:(slot+1)*m.embedDim], m.embed.data[id*m.embedDim:(id+1)*m.embedDim])
		}
		copy(row[3*m.embedDim:], cont[t][:])
	}
	out, ok := m.accelPredictMel(x, frames, inputs)
	if !ok {
		h := m.runTrunk(x, frames, inputs, m.inW, m.inB, m.blockW, m.blockB, m.normG, m.normB, m.dilations, m.kernel)
		out = pointwise(h, frames, m.hidden, m.outW.data, m.outB.data, m.mels)
	}
	result := make([][]float32, frames)
	for t := range result {
		result[t] = out[t*m.mels : (t+1)*m.mels]
	}
	return result, nil
}

// PredictF0はF0ブランチでフレームごとの相対log F0（/0.3）を予測する。
// contは音素内位置・対数長・アクセント特徴（幅はF0Context）。
func (m *TCN) PredictF0(ids [][3]int, cont [][]float32) ([]float32, error) {
	if !m.hasF0 {
		return nil, fmt.Errorf("speech timing model: no F0 head")
	}
	x, frames, inputs, err := m.buildContextInput(ids, cont)
	if err != nil || frames == 0 {
		return nil, err
	}
	if f0, _, ok := m.accelPredictProsody(x, frames, inputs, false); ok {
		return f0, nil
	}
	h := m.runTrunk(x, frames, inputs, m.f0InW, m.f0InB, m.f0BlockW, m.f0BlockB, m.f0NormG, m.f0NormB, m.f0Dilations, m.f0Kernel)
	return pointwise(h, frames, m.hidden, m.f0OutW.data, m.f0OutB.data, 1), nil
}

// PredictProsodyは共通トランクを一度だけ実行し、相対log F0（/0.3）と中心化dB/10を返す。
// エネルギーヘッドがないモデルではenergyはnil。
func (m *TCN) PredictProsody(ids [][3]int, cont [][]float32) (f0, energy []float32, err error) {
	if !m.hasF0 {
		return nil, nil, fmt.Errorf("speech timing model: no F0 head")
	}
	x, frames, inputs, err := m.buildContextInput(ids, cont)
	if err != nil || frames == 0 {
		return nil, nil, err
	}
	if f0, energy, ok := m.accelPredictProsody(x, frames, inputs, m.hasEnergy); ok {
		return f0, energy, nil
	}
	h := m.runTrunk(x, frames, inputs, m.f0InW, m.f0InB, m.f0BlockW, m.f0BlockB, m.f0NormG, m.f0NormB, m.f0Dilations, m.f0Kernel)
	f0 = pointwise(h, frames, m.hidden, m.f0OutW.data, m.f0OutB.data, 1)
	if m.hasEnergy {
		energy = pointwise(h, frames, m.hidden, m.energyW.data, m.energyB.data, 1)
	}
	return f0, energy, nil
}

func (m *TCN) buildContextInput(ids [][3]int, cont [][]float32) ([]float32, int, int, error) {
	frames := len(ids)
	if len(cont) != frames {
		return nil, 0, 0, fmt.Errorf("speech timing model: %d ids for %d context inputs", frames, len(cont))
	}
	if frames == 0 {
		return nil, 0, 0, nil
	}
	inputs := 3*m.embedDim + m.f0Context
	x := make([]float32, frames*inputs)
	for t := range frames {
		if len(cont[t]) != m.f0Context {
			return nil, 0, 0, fmt.Errorf("speech timing model: f0 context width %d", len(cont[t]))
		}
		row := x[t*inputs : (t+1)*inputs]
		for slot, id := range ids[t] {
			if id < 0 || id >= len(m.phones) {
				return nil, 0, 0, fmt.Errorf("speech timing model: phone id %d", id)
			}
			copy(row[slot*m.embedDim:(slot+1)*m.embedDim], m.embed.data[id*m.embedDim:(id+1)*m.embedDim])
		}
		copy(row[3*m.embedDim:], cont[t])
	}
	return x, frames, inputs, nil
}

func (m *TCN) runTrunk(x []float32, frames, inputs int, inW, inB tensor, blockW, blockB, normG, normB []tensor, dilations []int, kernel int) []float32 {
	h := pointwise(x, frames, inputs, inW.data, inB.data, m.hidden)
	y := make([]float32, frames*m.hidden)
	for index, dilation := range dilations {
		m.dilatedConv(h, y, frames, blockW[index], blockB[index], kernel, dilation)
		parallelFrames(frames, func(t int) {
			row := y[t*m.hidden : (t+1)*m.hidden]
			layerNorm(row, normG[index].data, normB[index].data)
			dst := h[t*m.hidden : (t+1)*m.hidden]
			for c, value := range row {
				dst[c] += gelu(value)
			}
		})
	}
	return h
}

func (m *TCN) dilatedConv(h, y []float32, frames int, w, b tensor, kernel, dilation int) {
	weights, biases := w.data, b.data
	hidden := m.hidden
	half := kernel / 2
	parallelFrames(frames, func(t int) {
		row := y[t*hidden : (t+1)*hidden]
		copy(row, biases)
		for k := range kernel {
			source := t + (k-half)*dilation
			if source < 0 || source >= frames {
				continue
			}
			input := h[source*hidden : (source+1)*hidden]
			tap := weights[k*hidden*hidden : (k+1)*hidden*hidden]
			o := 0
			for ; o+4 <= hidden; o += 4 {
				sums := dot4(input, tap[o*hidden:(o+4)*hidden], [4]float32{})
				for c, sum := range sums {
					row[o+c] += sum
				}
			}
			for ; o < hidden; o++ {
				rowWeights := tap[o*hidden : (o+1)*hidden]
				var sum float32
				for i, value := range input {
					sum += rowWeights[i] * value
				}
				row[o] += sum
			}
		}
	})
}

// 内積を連続メモリで計算するため、[out,in,k]を[k,out,in]へ並べ替える。
func kernelMajor(w tensor) tensor {
	out, in, kernel := w.shape[0], w.shape[1], w.shape[2]
	data := make([]float32, len(w.data))
	for o := range out {
		for i := range in {
			for k := range kernel {
				data[(k*out+o)*in+i] = w.data[(o*in+i)*kernel+k]
			}
		}
	}
	return tensor{shape: []int{kernel, out, in}, data: data}
}

func pointwise(x []float32, frames, inputs int, w, b []float32, outputs int) []float32 {
	y := make([]float32, frames*outputs)
	parallelFrames(frames, func(t int) {
		input := x[t*inputs : (t+1)*inputs]
		row := y[t*outputs : (t+1)*outputs]
		o := 0
		for ; o+4 <= outputs; o += 4 {
			sums := dot4(input, w[o*inputs:(o+4)*inputs], [4]float32{b[o], b[o+1], b[o+2], b[o+3]})
			copy(row[o:o+4], sums[:])
		}
		for ; o < outputs; o++ {
			weights := w[o*inputs : (o+1)*inputs]
			sum := b[o]
			for i, value := range input {
				sum += weights[i] * value
			}
			row[o] = sum
		}
	})
	return y
}

// 4出力で入力走査を共有する。各出力のfloat32加算順は変えない。
func dot4(input, weights []float32, sums [4]float32) [4]float32 {
	width := len(input)
	w0, w1 := weights[:width], weights[width:][:width]
	w2, w3 := weights[2*width:][:width], weights[3*width:][:width]
	s0, s1, s2, s3 := sums[0], sums[1], sums[2], sums[3]
	for i, value := range input {
		s0 += w0[i] * value
		s1 += w1[i] * value
		s2 += w2[i] * value
		s3 += w3[i] * value
	}
	return [4]float32{s0, s1, s2, s3}
}

func layerNorm(row, gamma, beta []float32) {
	var mean, variance float64
	for _, value := range row {
		mean += float64(value)
	}
	mean /= float64(len(row))
	for _, value := range row {
		d := float64(value) - mean
		variance += d * d
	}
	variance /= float64(len(row))
	scale := 1 / math.Sqrt(variance+1e-5)
	for c, value := range row {
		row[c] = float32((float64(value)-mean)*scale)*gamma[c] + beta[c]
	}
}

func gelu(value float32) float32 {
	x := float64(value)
	return float32(0.5 * x * (1 + math.Erf(x/math.Sqrt2)))
}

func parallelFrames(frames int, body func(int)) {
	parallelRanges(frames, func(start, end int) {
		for t := start; t < end; t++ {
			body(t)
		}
	})
}

func parallelRanges(frames int, body func(start, end int)) {
	workers := min(runtime.GOMAXPROCS(0), max(1, frames/16))
	if workers <= 1 {
		body(0, frames)
		return
	}
	var wg sync.WaitGroup
	chunk := (frames + workers - 1) / workers
	for start := 0; start < frames; start += chunk {
		end := min(frames, start+chunk)
		wg.Go(func() { body(start, end) })
	}
	wg.Wait()
}
