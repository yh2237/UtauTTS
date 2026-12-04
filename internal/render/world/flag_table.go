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

var worldFlagSpecs = []worldFlagSpec{
	// 声道・フォルマント系
	directWorldSpec(flags.Numerical("g", "Gender", "gen", "timbre", -100, 100, 0, "builtin").Primary(), worldrender.FlagGender),
	directWorldSpec(flags.Numerical("Mo", "Mouth Opening", "mo", "timbre", -100, 100, 0, "builtin").WithAliases("Ho"), worldrender.FlagMouth),
	directWorldSpec(flags.Numerical("Mt", "Tension", "mt", "timbre", -100, 100, 0, "builtin").Primary().WithAliases("Ht"), worldrender.FlagTension),
	directWorldSpec(flags.Numerical("ME", "Formant Emphasis", "me", "timbre", -100, 100, 0, "builtin"), worldrender.FlagFormantEmphasis),
	directWorldSpec(flags.Numerical("Mr", "Resonance (3kHz)", "mr", "timbre", -100, 100, 0, "builtin"), worldrender.FlagResonance),
	directWorldSpec(flags.Numerical("H", "Lowpass", "h", "timbre", 0, 99, 0, "builtin").Primary(), worldrender.FlagLowpass),
	directWorldSpec(flags.Numerical("C", "Softness", "c", "timbre", 0, 100, 0, "builtin"), worldrender.FlagSoftness),

	// 息・子音・ささやき系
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
	directWorldSpec(flags.Numerical("b", "Consonant Gain", "con", "breath", -20, 100, 0, "builtin"), worldrender.FlagConsonantGain),
	{
		desc: flags.Numerical("VO", "Voicing (Whisper)", "voic", "breath", 0, 100, 100, "builtin").Primary().WithAliases("Hv", "v"),
		apply: func(entry flags.Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				return
			}
			out[worldrender.FlagVoicingReduction] = 100 - clamp(float64(entry.Value), 0, 100)
		},
	},
	directWorldSpec(flags.Numerical("eb", "End Breathiness", "eb", "breath", 0, 100, 0, "builtin").Phrase(), worldrender.FlagEndBreathiness),

	// ピッチ・表現系
	directWorldSpec(flags.Numerical("t", "Pitch Shift (cents)", "t", "pitch", -1200, 1200, 0, "builtin"), worldrender.FlagPitchShiftCents),
	directWorldSpec(flags.Numerical("Mp", "Pitch Jitter", "mp", "pitch", 0, 100, 0, "builtin"), worldrender.FlagPitchJitter),
	{
		desc: flags.Numerical("MG", "Growl", "mg", "pitch", 0, 100, 0, "builtin").WithAliases("Hg", "HG", "gw"),
		apply: func(entry flags.Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				return
			}
			v := float64(entry.Value)
			if entry.Key == "gw" {
				// kuresamplerのgwは0..500なので0..100スケールへ変換する。
				v /= 5.0
			}
			out[worldrender.FlagGrowl] = clamp(v, 0, 100)
		},
	},
	directWorldSpec(flags.Numerical("MC", "Coarseness", "mc", "pitch", 0, 100, 0, "builtin"), worldrender.FlagCoarseness),
	{
		desc: flags.Numerical("W", "Robot", "w", "pitch", 0, 100, 0, "builtin"),
		apply: func(entry flags.Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				out[worldrender.FlagRobot] = 100
				return
			}
			out[worldrender.FlagRobot] = clamp(float64(entry.Value), 0, 100)
		},
	},

	// ダイナミクス系
	directWorldSpec(flags.Numerical("A", "Pitch Amplitude", "a", "dynamics", -100, 100, 0, "builtin"), worldrender.FlagPitchAmplitude),
	directWorldSpec(flags.Numerical("P", "Peak Compressor", "p", "dynamics", 0, 100, 0, "builtin").Phrase(), worldrender.FlagPeakCompressor),
}

var (
	worldDescriptorsCache []flags.Descriptor
	worldSpecByKey        map[string]worldFlagSpec
)

func init() {
	worldDescriptorsCache = make([]flags.Descriptor, len(worldFlagSpecs))
	worldSpecByKey = make(map[string]worldFlagSpec, len(worldFlagSpecs)*2)
	for i, spec := range worldFlagSpecs {
		worldDescriptorsCache[i] = spec.desc
		worldSpecByKey[spec.desc.Flag] = spec
		for _, alias := range spec.desc.Aliases {
			worldSpecByKey[alias] = spec
		}
	}
}

// Descriptorsは内蔵WORLDが解釈するフラグの定義。
func Descriptors() []flags.Descriptor {
	out := make([]flags.Descriptor, len(worldDescriptorsCache))
	for i, d := range worldDescriptorsCache {
		if len(d.Aliases) > 0 {
			d.Aliases = append([]string(nil), d.Aliases...)
		}
		if len(d.Options) > 0 {
			d.Options = append([]string(nil), d.Options...)
		}
		out[i] = d
	}
	return out
}

func parseFrames(set flags.FlagSet) worldrender.FrameFlags {
	if len(set.Entries) == 0 {
		return worldrender.FrameFlags{}
	}
	var out worldrender.FrameFlags
	var state worldParseState
	for _, entry := range set.Entries {
		spec, ok := worldSpecByKey[entry.Key]
		if !ok {
			continue
		}
		spec.apply(entry, &out, &state)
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
