package flags

import "github.com/yh2237/UtauTTS/internal/worldrender"

type worldParseState struct {
	bVal  float64
	mbVal float64
	hasB  bool
	hasMb bool
}

type worldFlagSpec struct {
	desc  Descriptor
	apply func(entry Entry, out *worldrender.FrameFlags, state *worldParseState)
}

func directWorldSpec(desc Descriptor, id worldrender.FlagID) worldFlagSpec {
	lo, hi := desc.Min, desc.Max
	return worldFlagSpec{
		desc: desc,
		apply: func(entry Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				return
			}
			out[id] = clamp(float64(entry.Value), lo, hi)
		},
	}
}

var worldFlagSpecs = []worldFlagSpec{
	// 声道・フォルマント系
	directWorldSpec(primaryNumFlag("g", "Gender", "gen", "timbre", -100, 100, 0, "builtin"), worldrender.FlagGender),
	directWorldSpec(withAliases(numFlag("Mo", "Mouth Opening", "mo", "timbre", -100, 100, 0, "builtin"), "Ho"), worldrender.FlagMouth),
	directWorldSpec(withAliases(primaryNumFlag("Mt", "Tension", "mt", "timbre", -100, 100, 0, "builtin"), "Ht"), worldrender.FlagTension),
	directWorldSpec(numFlag("ME", "Formant Emphasis", "me", "timbre", -100, 100, 0, "builtin"), worldrender.FlagFormantEmphasis),
	directWorldSpec(numFlag("Mr", "Resonance (3kHz)", "mr", "timbre", -100, 100, 0, "builtin"), worldrender.FlagResonance),
	directWorldSpec(primaryNumFlag("H", "Lowpass", "h", "timbre", 0, 99, 0, "builtin"), worldrender.FlagLowpass),
	directWorldSpec(numFlag("C", "Softness", "c", "timbre", 0, 100, 0, "builtin"), worldrender.FlagSoftness),

	// 息・子音・ささやき系
	{
		desc: primaryNumFlag("B", "Breathiness", "bre", "breath", 0, 100, 50, "builtin"),
		apply: func(entry Entry, _ *worldrender.FrameFlags, state *worldParseState) {
			if !entry.HasValue {
				return
			}
			state.bVal = (clamp(float64(entry.Value), 0, 100) - 50) * 2
			state.hasB = true
		},
	},
	{
		desc: numFlag("Mb", "Breathiness (Relative)", "mb", "breath", -100, 100, 0, "builtin"),
		apply: func(entry Entry, _ *worldrender.FrameFlags, state *worldParseState) {
			if !entry.HasValue {
				return
			}
			state.mbVal = clamp(float64(entry.Value), -100, 100)
			state.hasMb = true
		},
	},
	directWorldSpec(numFlag("b", "Consonant Gain", "con", "breath", -20, 100, 0, "builtin"), worldrender.FlagConsonantGain),
	{
		desc: withAliases(primaryNumFlag("VO", "Voicing (Whisper)", "voic", "breath", 0, 100, 100, "builtin"), "Hv", "v"),
		apply: func(entry Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				return
			}
			out[worldrender.FlagVoicingReduction] = 100 - clamp(float64(entry.Value), 0, 100)
		},
	},
	directWorldSpec(phraseNumFlag("eb", "End Breathiness", "eb", "breath", 0, 100, 0, "builtin"), worldrender.FlagEndBreathiness),

	// ピッチ・表現系
	directWorldSpec(numFlag("t", "Pitch Shift (cents)", "t", "pitch", -1200, 1200, 0, "builtin"), worldrender.FlagPitchShiftCents),
	directWorldSpec(numFlag("Mp", "Pitch Jitter", "mp", "pitch", 0, 100, 0, "builtin"), worldrender.FlagPitchJitter),
	{
		desc: withAliases(numFlag("MG", "Growl", "mg", "pitch", 0, 100, 0, "builtin"), "Hg", "HG", "gw"),
		apply: func(entry Entry, out *worldrender.FrameFlags, _ *worldParseState) {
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
	directWorldSpec(numFlag("MC", "Coarseness", "mc", "pitch", 0, 100, 0, "builtin"), worldrender.FlagCoarseness),
	{
		desc: numFlag("W", "Robot", "w", "pitch", 0, 100, 0, "builtin"),
		apply: func(entry Entry, out *worldrender.FrameFlags, _ *worldParseState) {
			if !entry.HasValue {
				out[worldrender.FlagRobot] = 100
				return
			}
			out[worldrender.FlagRobot] = clamp(float64(entry.Value), 0, 100)
		},
	},

	// ダイナミクス系
	directWorldSpec(numFlag("A", "Pitch Amplitude", "a", "dynamics", -100, 100, 0, "builtin"), worldrender.FlagPitchAmplitude),
	directWorldSpec(phraseNumFlag("P", "Peak Compressor", "p", "dynamics", 0, 100, 0, "builtin"), worldrender.FlagPeakCompressor),
}

var (
	worldDescriptorsCache []Descriptor
	worldSpecByKey        map[string]worldFlagSpec
)

func init() {
	worldDescriptorsCache = make([]Descriptor, len(worldFlagSpecs))
	worldSpecByKey = make(map[string]worldFlagSpec, len(worldFlagSpecs)*2)
	for i, spec := range worldFlagSpecs {
		worldDescriptorsCache[i] = spec.desc
		worldSpecByKey[spec.desc.Flag] = spec
		for _, alias := range spec.desc.Aliases {
			worldSpecByKey[alias] = spec
		}
	}
}

func WorldDescriptors() []Descriptor {
	out := make([]Descriptor, len(worldDescriptorsCache))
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

func ParseWorldFrames(set FlagSet) worldrender.FrameFlags {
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

func ParseWorld(raw string) worldrender.FrameFlags {
	return ParseWorldFrames(ParseWithDescriptors(raw, worldDescriptorsCache))
}
