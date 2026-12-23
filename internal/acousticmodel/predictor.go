package acousticmodel

import (
	"math"
	"slices"
)

const (
	predictorWidth    = 192
	predictorRoles    = 4
	predictorStresses = 4
	predictorOutputs  = modelOrders + 2

	leadingSilenceMS  = 280.0
	trailingSilenceMS = 300.0

	silencePhone, pausePhone = "sil", "pau"
)

type Phone struct {
	Symbol         string
	Role           string
	Stress         int
	Word           int
	StartMS, EndMS float64
}

type predictor struct {
	phones                   map[string]int
	phone, role, stress      []float32
	phoneInput, frameInput   linear
	phoneBlocks, frameBlocks []block
	norm                     layerNorm
	output                   linear
}

func (w *weights) predictor(symbols []string) predictor {
	phones := make(map[string]int, len(symbols))
	for i, symbol := range symbols {
		phones[symbol] = i
	}
	return predictor{
		phones:      phones,
		phone:       w.values("predictor.phone.weight", len(symbols), predictorWidth),
		role:        w.values("predictor.role.weight", predictorRoles, predictorWidth),
		stress:      w.values("predictor.stress.weight", predictorStresses, predictorWidth),
		phoneInput:  w.linear("predictor.phone_input", predictorWidth, 5),
		frameInput:  w.linear("predictor.frame_input", predictorWidth, 9),
		phoneBlocks: w.blocks("predictor.phone_blocks", predictorWidth, 5, 1, 1, 1, 1),
		frameBlocks: w.blocks("predictor.frame_blocks", predictorWidth, 9, 1, 2, 1, 3, 1, 1),
		norm:        w.layerNorm("predictor.norm", predictorWidth),
		output:      w.linear("predictor.output", predictorOutputs, predictorWidth),
	}
}

type segment struct {
	phone, role, stress int
	wordStart, wordEnd  bool
	startMS, endMS      float64
}

func (s segment) lengthMS() float64 { return max(1, s.endMS-s.startMS) }

func (p predictor) segments(phones []Phone) []segment {
	phones = slices.DeleteFunc(slices.Clone(phones), func(phone Phone) bool {
		_, known := p.phones[phone.Symbol]
		return !known
	})
	if len(phones) == 0 {
		return nil
	}
	first, last := phones[0].StartMS, phones[len(phones)-1].EndMS
	leading := max(0, math.Round((leadingSilenceMS-first)/frameMS)) * frameMS
	result := []segment{{phone: p.phones[silencePhone], startMS: -leading, endMS: first}}
	for i, phone := range phones {
		if i > 0 && phone.StartMS-phones[i-1].EndMS > 1 {
			result = append(result, segment{phone: p.phones[pausePhone], startMS: phones[i-1].EndMS, endMS: phone.StartMS})
		}
		s := segment{
			phone: p.phones[phone.Symbol], role: 1 + slices.Index([]string{"onset", "nucleus", "coda"}, phone.Role),
			wordStart: i == 0 || phones[i-1].Word != phone.Word,
			wordEnd:   i == len(phones)-1 || phones[i+1].Word != phone.Word,
			startMS:   phone.StartMS, endMS: phone.EndMS,
		}
		if phone.Role == "nucleus" {
			s.stress = min(max(0, phone.Stress), predictorStresses-1)
		}
		result = append(result, s)
	}
	return append(result, segment{phone: p.phones[silencePhone], startMS: last, endMS: last + trailingSilenceMS})
}

func (p predictor) predict(phones []Phone) (coefficients, levelsDB []float64, voiced []bool) {
	segments := p.segments(phones)
	if len(segments) == 0 {
		return nil, nil, nil
	}
	context := p.phoneContext(segments)
	start := segments[0].startMS
	frames := int((segments[len(segments)-1].endMS - start) / frameMS)
	inputs, at := make([]float32, 0, frames*9), make([]int, frames)
	current := 0
	for frame := range at {
		ms := start + float64(frame)*frameMS
		for current+1 < len(segments) && segments[current+1].startMS <= ms+1e-3 {
			current++
		}
		at[frame] = current
		length, after, before := segments[current].lengthMS(), ms-segments[current].startMS, segments[current].endMS-ms
		for _, v := range [9]float64{
			after / length, clamp(after, 0, 200) / 100, clamp(before, 0, 200) / 100, math.Log(length / 80),
			math.Exp(-after / 20), math.Exp(-before / 20), math.Exp(-after / 60), math.Exp(-before / 60), 1,
		} {
			inputs = append(inputs, float32(v))
		}
	}
	state := p.frameInput.apply(inputs)
	for frame, i := range at {
		add(state[frame*predictorWidth:], context[i*predictorWidth:(i+1)*predictorWidth])
	}
	for _, block := range p.frameBlocks {
		block.apply(state)
	}
	p.norm.apply(state)
	output := p.output.apply(state)
	for row := range slices.Chunk(output[int(-start/frameMS)*predictorOutputs:], predictorOutputs) {
		for _, v := range row[:modelOrders] {
			coefficients = append(coefficients, float64(v))
		}
		levelsDB, voiced = append(levelsDB, float64(row[modelOrders])), append(voiced, row[modelOrders+1] > 0)
	}
	return coefficients, levelsDB, voiced
}

func (p predictor) phoneContext(segments []segment) []float32 {
	length := func(i int) float32 {
		if i < 0 || i >= len(segments) {
			return 0
		}
		return float32(math.Log(segments[i].lengthMS() / 80))
	}
	flag := func(value bool) float32 {
		if value {
			return 1
		}
		return 0
	}
	inputs := make([]float32, 0, len(segments)*5)
	for i, s := range segments {
		inputs = append(inputs, length(i), length(i-1), length(i+1), flag(s.wordStart), flag(s.wordEnd))
	}
	state := p.phoneInput.apply(inputs)
	for i, s := range segments {
		row := state[i*predictorWidth : (i+1)*predictorWidth]
		add(row, p.phone[s.phone*predictorWidth:(s.phone+1)*predictorWidth])
		add(row, p.role[s.role*predictorWidth:(s.role+1)*predictorWidth])
		add(row, p.stress[s.stress*predictorWidth:(s.stress+1)*predictorWidth])
	}
	for _, block := range p.phoneBlocks {
		block.apply(state)
	}
	return state
}
