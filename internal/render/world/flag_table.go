package world

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

type worldParseState struct {
	bVal  float64
	mbVal float64
	hasB  bool
	hasMb bool
}

type worldFlagSpec struct {
	desc  flags.Descriptor
	apply func(entry flags.Entry, out *worldrender.FrameFlags, state *worldParseState)
}

func directWorldSpec(desc flags.Descriptor, id worldrender.FlagID) worldFlagSpec {
	lo, hi := desc.Min, desc.Max
	return worldFlagSpec{
		desc: desc,
		apply: func(entry flags.Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				return
			}
			out[id] = clamp(float64(entry.Value), lo, hi)
		},
	}
}

func reductionWorldSpec(desc flags.Descriptor, id worldrender.FlagID) worldFlagSpec {
	return worldFlagSpec{
		desc: desc,
		apply: func(entry flags.Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				return
			}
			out[id] = 100 - clamp(float64(entry.Value), 0, 100)
		},
	}
}

var worldFlagSpecs = []worldFlagSpec{
	directWorldSpec(flags.Numerical("g", "Gender", "gen", "timbre", -100, 100, 0, "builtin").Primary(), worldrender.FlagGender),
	directWorldSpec(flags.Numerical("Mt", "Tension", "mt", "timbre", -100, 100, 0, "builtin").Primary(), worldrender.FlagTension),
	directWorldSpec(flags.Numerical("H", "Lowpass", "lpf", "timbre", 0, 99, 0, "builtin").Primary(), worldrender.FlagLowpass),
	directWorldSpec(flags.Numerical("h", "Highpass", "hpf", "timbre", 0, 99, 0, "builtin"), worldrender.FlagHighpass),
	{
		desc: flags.Numerical("B", "Breathiness", "bre", "breath", 0, 100, 50, "builtin").Primary(),
		apply: func(entry flags.Entry, _ *worldrender.FrameFlags, state *worldParseState) {
			if !entry.HasValue {
				return
			}
			state.bVal = (clamp(float64(entry.Value), 0, 100) - 50) * 2
			state.hasB = true
		},
	},
	{
		desc: flags.Numerical("Mb", "Breathiness (Relative)", "mb", "breath", -100, 100, 0, "builtin"),
		apply: func(entry flags.Entry, _ *worldrender.FrameFlags, state *worldParseState) {
			if !entry.HasValue {
				return
			}
			state.mbVal = clamp(float64(entry.Value), -100, 100)
			state.hasMb = true
		},
	},
	reductionWorldSpec(flags.Numerical("Y", "Vowel Breathiness", "y", "breath", 0, 100, 100, "builtin"), worldrender.FlagVowelBreathReduction),
	reductionWorldSpec(flags.Numerical("Mv", "Voicing", "voi", "breath", 0, 100, 100, "builtin").Primary(), worldrender.FlagVoicingReduction),
	directWorldSpec(flags.Numerical("t", "Pitch Shift (cents)", "t", "pitch", -1200, 1200, 0, "builtin"), worldrender.FlagPitchShiftCents),
	{
		desc: flags.Toggle("W", "Robot", "w", "pitch", "builtin"),
		apply: func(entry flags.Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				out[worldrender.FlagRobot] = 100
				return
			}
			out[worldrender.FlagRobot] = clamp(float64(entry.Value), 0, 100)
		},
	},
	directWorldSpec(flags.Numerical("P", "Peak Compressor", "p", "dynamics", 0, 100, 0, "builtin").Phrase(), worldrender.FlagPeakCompressor),
}

var (
	worldDescriptorsCache []flags.Descriptor
	worldSpecByKey        map[string]worldFlagSpec
)

func init() {
	worldDescriptorsCache = make([]flags.Descriptor, len(worldFlagSpecs))
	worldSpecByKey = make(map[string]worldFlagSpec, len(worldFlagSpecs))
	for i, spec := range worldFlagSpecs {
		worldDescriptorsCache[i] = spec.desc
		worldSpecByKey[spec.desc.Flag] = spec
	}
}

// Descriptorsは内蔵WORLDが解釈するフラグの定義。
func Descriptors() []flags.Descriptor {
	return append([]flags.Descriptor(nil), worldDescriptorsCache...)
}

func parseFrames(set flags.FlagSet) worldrender.FrameFlags {
	if len(set.Entries) == 0 {
		return worldrender.FrameFlags{}
	}
	var out worldrender.FrameFlags
	var state worldParseState
	for _, entry := range set.Entries {
		if spec, ok := worldSpecByKey[entry.Key]; ok {
			spec.apply(entry, &out, &state)
		}
	}
	if state.hasB || state.hasMb {
		out[worldrender.FlagBreathiness] = clamp(state.bVal+state.mbVal, -100, 100)
	}
	return out
}

func parseWorldFlags(raw string) worldrender.FrameFlags {
	return parseFrames(flags.ParseWithDescriptors(raw, worldDescriptorsCache))
}

func clamp(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return math.Max(lo, math.Min(hi, 0))
	}
	return math.Max(lo, math.Min(hi, v))
}
