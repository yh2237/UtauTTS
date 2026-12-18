package worldrender

import "math"

// FramePeriodMSはF0曲線とWORLD解析のフレーム間隔。
const FramePeriodMS = 10.0

// SourceEndMSは切り出し範囲の終端時刻を返す。cutoffが負ならoffsetからの長さ指定。
func SourceEndMS(sourceDurationMS, offsetMS, cutoffMS float64) float64 {
	if cutoffMS < 0 {
		return offsetMS - cutoffMS
	}
	return sourceDurationMS - cutoffMS
}

func sourceExactBaseMS(offsetMS float64) float64 {
	return math.Max(0, offsetMS)
}

func sourceFrameBaseMS(offsetMS float64) float64 {
	return math.Floor(sourceExactBaseMS(offsetMS)/FramePeriodMS) * FramePeriodMS
}

func sourceShiftMS(offsetMS float64) float64 {
	return sourceExactBaseMS(offsetMS) - sourceFrameBaseMS(offsetMS)
}

// Phraseは1つの句をWORLDで描画するための入力。
type Phrase struct {
	SampleRate int
	F0Curve    []float64
	Units      []Unit
	// TimingWarpは日本語の時間伸縮の入力。nilは無効。
	TimingWarp *TimingWarp
	// Flagsはフレーム単位のWORLD声質フラグ。空なら無加工。
	Flags []FrameFlags
}

type FlagID int

const (
	FlagGender FlagID = iota
	FlagMouth
	FlagTension
	FlagFormantEmphasis
	FlagResonance
	FlagLowpass
	FlagSoftness
	FlagBreathiness
	FlagConsonantGain
	FlagVoicingReduction
	FlagEndBreathiness
	FlagPitchShiftCents
	FlagPitchJitter
	FlagGrowl
	FlagCoarseness
	FlagRobot
	FlagPitchAmplitude
	FlagPeakCompressor
	NumFlags
)

// FrameFlagsは1フレームに適用するWORLD声質フラグの配列。全要素0なら中立（無加工）。
type FrameFlags [NumFlags]float64

func (f FrameFlags) IsNeutral() bool {
	return f == (FrameFlags{})
}

func LerpFrameFlags(a, b FrameFlags, t float64) FrameFlags {
	var out FrameFlags
	for i := FlagID(0); i < NumFlags; i++ {
		out[i] = a[i]*(1-t) + b[i]*t
	}
	return out
}

// BlendFrameFlagsは前後フレームとの3点窓（0.25, 0.5, 0.25）で平滑化する。
func BlendFrameFlags(prev, curr, next FrameFlags) FrameFlags {
	var out FrameFlags
	for i := FlagID(0); i < NumFlags; i++ {
		out[i] = 0.25*prev[i] + 0.5*curr[i] + 0.25*next[i]
	}
	return out
}

// SpeechAnchorは切り出し原音の時刻を出力内の時刻へ対応付ける。
type SpeechAnchor struct {
	SourceMS float64 `json:"source_ms"`
	TargetMS float64 `json:"target_ms"`
}

// SpeechTimingは切り出し後の音源を基準とする位置を示す。
type SpeechTiming struct {
	Anchors                   []SpeechAnchor `json:"anchors,omitempty"`
	CodaRelease               bool           `json:"coda_release,omitempty"`
	SeparateRelease           bool           `json:"separate_release,omitempty"`
	PreserveStopOnly          bool           `json:"preserve_stop_only,omitempty"`
	UnitIndex                 int            `json:"unit_index"`
	SourceOnsetMS             float64        `json:"source_onset_ms"`
	SourceTransientMS         float64        `json:"source_transient_ms,omitempty"`
	SourceTransientDurationMS float64        `json:"source_transient_duration_ms,omitempty"`
	TargetOnsetMS             float64        `json:"target_onset_ms"`
	ReleaseMS                 float64        `json:"release_ms,omitempty"`
	ProtectStop               bool           `json:"protect_stop,omitempty"`
	VowelJoin                 bool           `json:"vowel_join,omitempty"`
	TargetFixedMS             float64        `json:"target_fixed_ms,omitempty"`
	TargetJoinMS              float64        `json:"target_join_ms,omitempty"`
}

type SpeechResult struct {
	UnitIndex        int     `json:"unit_index"`
	RetimeApplied    bool    `json:"retime_applied"`
	TargetFixedMS    float64 `json:"target_fixed_ms"`
	JoinApplied      bool    `json:"join_applied"`
	StopBurstApplied bool    `json:"stop_burst_applied,omitempty"`
	StopBurstGain    float64 `json:"stop_burst_gain,omitempty"`
}

// TimingWarpは時間伸縮の入力。タイムラインは本体で計算し、bridgeは消費するだけ。
type TimingWarp struct {
	Strength float64          `json:"strength"`
	Language string           `json:"language,omitempty"`
	Spans    []TimingWarpSpan `json:"spans"`
	Starts   []float64        `json:"starts,omitempty"`
	Ends     []float64        `json:"ends,omitempty"`
}

// TimingWarpSpanはフレーズ先頭基準の音素区間（秒）。
type TimingWarpSpan struct {
	Label string  `json:"label"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}
