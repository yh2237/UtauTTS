package openutau

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/tts"
	"gopkg.in/yaml.v3"
)

// 1発話を1パート、音源ごとに1トラック、モーラごとに1ノートへ対応付ける。

const utauTTSProjectFormat = "utautts-project"

// UtauTTSPhonemeOverrideはユニット1つの上書き。Positionはモーラの番号、Roleはmora・transition・ending。
// UnitIndexは旧形式で、合成計画のユニット配列の番号。
type UtauTTSPhonemeOverride struct {
	UnitIndex   *int          `json:"unit_index,omitempty"`
	Position    *int          `json:"position,omitempty"`
	Role        string        `json:"role,omitempty"`
	Ordinal     int           `json:"ordinal,omitempty"`
	FlagEntries []flags.Entry `json:"flag_entries,omitempty"`
}

type UtauTTSProject struct {
	Format        string             `json:"format"`
	FormatVersion int                `json:"format_version"`
	AppVersion    string             `json:"app_version,omitempty"`
	Utterances    []UtauTTSUtterance `json:"utterances"`
	SelectedIndex int                `json:"selected_index,omitempty"`
}

type UtauTTSUtterance struct {
	Text                 string                   `json:"text"`
	VoicebankID          string                   `json:"voicebank_id"`
	Language             string                   `json:"language,omitempty"`
	Phonemizer           string                   `json:"phonemizer,omitempty"`
	Method               string                   `json:"method,omitempty"`
	ModelID              string                   `json:"model_id,omitempty"`
	Renderer             string                   `json:"renderer,omitempty"`
	Resampler            string                   `json:"resampler,omitempty"`
	Wavtool              string                   `json:"wavtool,omitempty"`
	FlagEntries          []flags.Entry            `json:"flag_entries,omitempty"`
	PhonemeOverrides     []UtauTTSPhonemeOverride `json:"phoneme_overrides,omitempty"`
	AliasPolicy          string                   `json:"alias_policy,omitempty"`
	Tone                 string                   `json:"tone"`
	Color                string                   `json:"color,omitempty"`
	MoraDurationMS       float64                  `json:"mora_duration_ms"`
	PauseDurationMS      float64                  `json:"pause_duration_ms"`
	Intonation           float64                  `json:"intonation"`
	ApplyPitch           bool                     `json:"apply_pitch"`
	PitchPoints          []float64                `json:"pitch_points,omitempty"`
	PitchFrames          []float64                `json:"pitch_frames,omitempty"`
	MoraDurationsMS      []float64                `json:"mora_durations_ms,omitempty"`
	MoraPositionsMS      []float64                `json:"mora_positions_ms,omitempty"`
	AutomaticPitchPoints []float64                `json:"automatic_pitch_points,omitempty"`
	AutomaticFramePitch  []float64                `json:"automatic_frame_pitch,omitempty"`
	AutomaticFrameMS     float64                  `json:"automatic_frame_ms,omitempty"`
	AutomaticMoraDurMS   []float64                `json:"automatic_mora_durations_ms,omitempty"`
	AutomaticMoraPosMS   []float64                `json:"automatic_mora_positions_ms,omitempty"`
	ManualPitchEdited    bool                     `json:"manual_pitch_edited"`
	ManualMoraDurEdited  bool                     `json:"manual_mora_duration_edited"`
	AnalysisCache        UtauTTSAnalysisCache     `json:"analysis_cache"`
}

type UtauTTSAnalysisCache struct {
	Reading string        `json:"reading"`
	Morae   []UtauTTSMora `json:"morae"`
}

type UtauTTSMora struct {
	Position  int    `json:"position"`
	Mora      string `json:"mora"`
	Pause     bool   `json:"pause"`
	Consonant string `json:"consonant,omitempty"`
	Vowel     string `json:"vowel,omitempty"`
}

func LoadUtauTTSProject(path string) (*UtauTTSProject, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read UtauTTS project: %w", err)
	}
	return ParseUtauTTSProject(data)
}

func ParseUtauTTSProject(data []byte) (*UtauTTSProject, error) {
	var project UtauTTSProject
	if err := json.Unmarshal(data, &project); err != nil {
		return nil, fmt.Errorf("parse UtauTTS project: %w", err)
	}
	if project.Format != utauTTSProjectFormat {
		return nil, fmt.Errorf("not a UtauTTS project file (format %q)", project.Format)
	}
	if project.FormatVersion < 1 {
		return nil, fmt.Errorf("unsupported UtauTTS project format version %d", project.FormatVersion)
	}
	for index := range project.Utterances {
		utterance := &project.Utterances[index]
		if utterance.VoicebankID == "" {
			return nil, fmt.Errorf("utterance %d: missing voicebank_id", index)
		}
		if utterance.Tone == "" {
			utterance.Tone = "C4"
		}
		if _, err := ToneToMIDI(utterance.Tone); err != nil {
			return nil, fmt.Errorf("utterance %d: tone %q: %w", index, utterance.Tone, err)
		}
	}
	return &project, nil
}

type ExportOptions struct {
	// ProjectNameはUSTXのプロジェクト名(既定値はUtauTTS Project)。
	ProjectName string
	// BPMはミリ秒をtickへ変換するテンポ(既定値120)。
	BPM float64
	// Renditionsは発話と同じ順の合成結果。nilの発話はプロジェクトの曲線と時刻から作る。
	Renditions []*Rendition
	// Curvesは保存済みの自動曲線がない発話に使うフレーム輪郭。
	// どちらもなければモーラ単位の値を使う。
	Curves          []FrameCurve
	FlagDescriptors func(renderer, resampler string) []flags.Descriptor
}

const defaultPhonemizer = "OpenUtau.Core.DefaultPhonemizer"

// FrameCurveはFrameMS間隔のフレーム単位ピッチ輪郭(cent)。
type FrameCurve struct {
	FrameMS float64
	Cents   []float64
}

func curveCentsAt(curve *FrameCurve, tMS float64) float64 {
	if curve == nil || curve.FrameMS <= 0 || len(curve.Cents) == 0 {
		return 0
	}
	position := tMS / curve.FrameMS
	left := int(math.Floor(position))
	if left < 0 {
		return curve.Cents[0]
	}
	if left >= len(curve.Cents)-1 {
		return curve.Cents[len(curve.Cents)-1]
	}
	progress := position - float64(left)
	return curve.Cents[left]*(1-progress) + curve.Cents[left+1]*progress
}

func ExportUSTX(project *UtauTTSProject, opts ExportOptions) ([]byte, error) {
	if opts.ProjectName == "" {
		opts.ProjectName = "UtauTTS Project"
	}
	if opts.BPM <= 0 {
		opts.BPM = 120
	}
	ticksPerMS := float64(ustxResolution) * opts.BPM / 60000

	document := USTXProject{
		Name:           opts.ProjectName,
		Comment:        "Exported by UtauTTS",
		OutputDir:      "Vocal",
		CacheDir:       "UCache",
		USTXVersion:    "0.6",
		BPM:            opts.BPM,
		BeatPerBar:     4,
		BeatUnit:       4,
		Resolution:     ustxResolution,
		TimeSignatures: []USTXTimeSignature{{BarPosition: 0, BeatPerBar: 4, BeatUnit: 4}},
		Tempos:         []USTXTempo{{Position: 0, BPM: opts.BPM}},
		Expressions:    defaultUSTXExpressions(),
		ExpSelectors:   []string{"dyn", "pitd", "clr", "eng", "vel", "vol", "atk", "dec", "gen", "bre"},
	}

	trackByKey := make(map[string]int)
	nextPartPosition := 0
	for utteranceIndex, utterance := range project.Utterances {
		// 参照照合の音は原音をつなぐOpenUtauでは再現できないので書き出さない。
		if utterance.Method == tts.MethodReferenceMatching || !hasVoicedMora(utterance) {
			continue
		}
		var rendition *Rendition
		if utteranceIndex < len(opts.Renditions) {
			rendition = opts.Renditions[utteranceIndex]
		}
		phonemizer := defaultPhonemizer
		if rendition != nil && rendition.Phonemizer != "" {
			phonemizer = rendition.Phonemizer
		}
		var descriptors []flags.Descriptor
		if opts.FlagDescriptors != nil {
			descriptors = opts.FlagDescriptors(utterance.Renderer, utterance.Resampler)
		}

		// OpenUtauはレンダラーとツールと音素化をトラックに持つので、それらと音源が同じカードを1トラックにまとめる。
		classicTools := strings.EqualFold(utterance.Renderer, "classic")
		var settings *USTXRendererSettings
		if classicTools {
			settings = &USTXRendererSettings{
				Renderer:  "CLASSIC",
				Resampler: filepath.FromSlash(utterance.Resampler),
				Wavtool:   filepath.FromSlash(utterance.Wavtool),
			}
		}
		trackKey := utterance.VoicebankID + "\x00" + phonemizer
		if settings != nil {
			trackKey += "\x00" + settings.Resampler + "\x00" + settings.Wavtool
		}
		trackIndex, ok := trackByKey[trackKey]
		if !ok {
			trackIndex = len(document.Tracks)
			trackByKey[trackKey] = trackIndex
			document.Tracks = append(document.Tracks, USTXTrack{
				TrackName:        utterance.VoicebankID,
				Singer:           utterance.VoicebankID,
				Phonemizer:       phonemizer,
				TrackColor:       "Blue",
				VoiceColors:      []string{""},
				RendererSettings: settings,
			})
		}

		part, err := utteranceToVoicePart(utterance, rendition, descriptors, document.Expressions, trackIndex, ticksPerMS, utteranceCurve(utterance, opts.Curves, utteranceIndex))
		if err != nil {
			return nil, fmt.Errorf("utterance %q: %w", utterance.Text, err)
		}
		// カードの順番を保ち、音源が異なるカードも同時再生されないように並べる。
		part.Position = nextPartPosition
		var partEnd int
		if len(part.Notes) > 0 {
			last := part.Notes[len(part.Notes)-1]
			partEnd = last.Position + last.Duration
		}
		document.VoiceParts = append(document.VoiceParts, part)
		nextPartPosition = part.Position + partEnd + ustxResolution
	}
	if len(document.VoiceParts) == 0 {
		return nil, errors.New("project contains no utterances with notes to export")
	}

	data, err := yaml.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("marshal USTX: %w", err)
	}
	return data, nil
}

func utteranceCurve(utterance UtauTTSUtterance, curves []FrameCurve, index int) *FrameCurve {
	if len(utterance.AutomaticFramePitch) > 0 {
		frameMS := utterance.AutomaticFrameMS
		if frameMS <= 0 {
			frameMS = 10
		}
		return &FrameCurve{FrameMS: frameMS, Cents: utterance.AutomaticFramePitch}
	}
	if index < len(curves) && curves[index].FrameMS > 0 && len(curves[index].Cents) > 0 {
		return &curves[index]
	}
	return nil
}

func hasVoicedMora(utterance UtauTTSUtterance) bool {
	for _, mora := range utterance.AnalysisCache.Morae {
		if !mora.Pause && mora.Mora != "" {
			return true
		}
	}
	return false
}

func utteranceToVoicePart(utterance UtauTTSUtterance, rendition *Rendition, descriptors []flags.Descriptor, expressions map[string]USTXExpr, trackIndex int, ticksPerMS float64, curve *FrameCurve) (USTXVoicePart, error) {
	part := USTXVoicePart{
		Name:     firstLine(utterance.Text),
		Comment:  utterance.AnalysisCache.Reading,
		TrackNo:  trackIndex,
		Position: 0,
	}
	morae := utterance.AnalysisCache.Morae
	var timings []prosody.MoraTiming
	var centsAt func(ms float64) float64
	if rendition != nil {
		if len(rendition.Morae) != len(morae) {
			return USTXVoicePart{}, fmt.Errorf("rendition has %d morae, want %d", len(rendition.Morae), len(morae))
		}
		timings = make([]prosody.MoraTiming, len(morae))
		for index, mora := range rendition.Morae {
			timings[index] = prosody.MoraTiming{StartMS: mora.StartMS, DurationMS: mora.DurationMS}
		}
		centsAt = rendition.Pitch.At
	} else {
		var err error
		if timings, centsAt, err = projectPitch(utterance, curve); err != nil {
			return USTXVoicePart{}, err
		}
	}

	var spans []noteSpan
	var moraIndices []int
	for index, mora := range morae {
		if mora.Pause {
			continue
		}
		start := int(math.Round(timings[index].StartMS * ticksPerMS))
		end := int(math.Round((timings[index].StartMS + timings[index].DurationMS) * ticksPerMS))
		if len(spans) > 0 {
			start = max(start, spans[len(spans)-1].end)
		}
		spans = append(spans, noteSpan{start: start, end: max(end, start+1)})
		moraIndices = append(moraIndices, index)
	}
	if len(spans) == 0 {
		return USTXVoicePart{}, fmt.Errorf("no notes to export")
	}
	baked := bakeNotes(spans, ticksPerMS, func(tick float64) float64 { return centsAt(tick / ticksPerMS) })

	baseFlags := flags.FlagSet{Entries: utterance.FlagEntries}.String()
	// ノートに付けられるのはモーラのユニットのフラグだけ。
	unitFlagsByPosition := make(map[int]string, len(utterance.PhonemeOverrides))
	for _, ov := range utterance.PhonemeOverrides {
		if ov.Position == nil || (ov.Role != "" && ov.Role != "mora") || len(ov.FlagEntries) == 0 {
			continue
		}
		unitFlagsByPosition[*ov.Position] = flags.FlagSet{Entries: ov.FlagEntries}.String()
	}

	for i, span := range spans {
		index := moraIndices[i]
		baked := baked[i]
		// USTXのピッチ点: Xはノート先頭からのms、Yはノートの高さからの0.1半音。
		pitchData := make([]USTXPitchPoint, len(baked.points))
		for j, point := range baked.points {
			pitchData[j] = USTXPitchPoint{
				X:     roundThousandth(float64(point.x-span.start) / ticksPerMS),
				Y:     roundThousandth((point.y - float64(baked.tone*100)) / 10),
				Shape: point.shape,
			}
		}
		noteFlags := flags.MergeUnit(descriptors, baseFlags, unitFlagsByPosition[index])
		note := USTXNote{
			Position: span.start,
			Duration: span.end - span.start,
			Tone:     baked.tone,
			Lyric:    exportLyric(morae[index], part.Notes),
			Vibrato:  USTXVibrato{Length: 0, Period: 175, Depth: 25, In: 10, Out: 10, Shift: 0, Drift: 0},
			Pitch: USTXPitch{
				Data:      pitchData,
				SnapFirst: baked.snapFirst,
			},
			PhonemeExpressions: buildNoteFlagExpressions(noteFlags, descriptors, expressions),
		}
		if rendition != nil {
			mora := rendition.Morae[index]
			if mora.Volume != nil {
				note.PhonemeExpressions = append(note.PhonemeExpressions, USTXPhonemeExpression{Index: 0, Abbr: "vol", Value: *mora.Volume})
			}
			if mora.PreutterDelta != nil || mora.OverlapDelta != nil {
				note.PhonemeOverrides = append(note.PhonemeOverrides, USTXPhonemeOverride{
					Index: 0, PreutterDelta: mora.PreutterDelta, OverlapDelta: mora.OverlapDelta,
				})
			}
		}
		part.Notes = append(part.Notes, note)
	}
	return part, nil
}

func roundThousandth(value float64) float64 {
	return math.Round(value*1000) / 1000
}

func projectPitch(utterance UtauTTSUtterance, curve *FrameCurve) ([]prosody.MoraTiming, func(ms float64) float64, error) {
	toneName := utterance.Tone
	if strings.TrimSpace(toneName) == "" {
		toneName = "C4"
	}
	tone, err := ToneToMIDI(toneName)
	if err != nil {
		return nil, nil, err
	}
	moraDuration := utterance.MoraDurationMS
	if moraDuration <= 0 {
		moraDuration = 140
	}
	pauseDuration := utterance.PauseDurationMS
	if pauseDuration <= 0 {
		pauseDuration = 180
	}

	durations := utterance.MoraDurationsMS
	if !utterance.ManualMoraDurEdited || len(durations) == 0 {
		durations = utterance.AutomaticMoraDurMS
	}
	positions := utterance.MoraPositionsMS
	if !utterance.ManualMoraDurEdited || len(positions) == 0 {
		if len(utterance.AutomaticMoraPosMS) > 0 {
			positions = utterance.AutomaticMoraPosMS
		} else {
			positions = nil
		}
	}
	timings := make([]prosody.MoraTiming, len(utterance.AnalysisCache.Morae))
	cursorMS := 0.0
	durationMS := 0.0
	usedPositions := len(positions) > 0
	for index, mora := range utterance.AnalysisCache.Morae {
		if mora.Pause {
			if !usedPositions {
				timings[index] = prosody.MoraTiming{StartMS: cursorMS, DurationMS: pauseDuration}
				cursorMS += pauseDuration
				durationMS = math.Max(durationMS, cursorMS)
			}
			continue
		}
		duration := moraDuration
		if index < len(durations) && durations[index] > 0 {
			duration = durations[index]
		}
		position := cursorMS
		if usedPositions && index < len(positions) {
			position = positions[index]
		}
		timings[index] = prosody.MoraTiming{StartMS: position, DurationMS: duration}
		cursorMS = position + duration
		durationMS = math.Max(durationMS, cursorMS)
	}

	var manualCurve *FrameCurve
	if utterance.ManualPitchEdited && (len(utterance.PitchPoints) > 0 || len(utterance.PitchFrames) > 0) {
		manual := prosody.ManualPitchFile{Version: prosody.ManualPitchVersion, Mode: "offset"}
		for _, cents := range utterance.PitchFrames {
			if math.Abs(cents) > 0.1 {
				manual.Mode = "frames"
				manual.FrameMS = utterance.AutomaticFrameMS
				if manual.FrameMS <= 0 {
					manual.FrameMS = 10
				}
				manual.Frames = utterance.PitchFrames
				break
			}
		}
		morae := make([]linguistics.Mora, len(timings))
		for index, mora := range utterance.AnalysisCache.Morae {
			morae[index] = linguistics.Mora{Text: mora.Mora, Pause: mora.Pause}
			if !mora.Pause && index < len(utterance.PitchPoints) {
				manual.Points = append(manual.Points, prosody.ManualPitchPoint{Position: index, Cents: utterance.PitchPoints[index]})
			}
		}
		if err := manual.Validate(); err != nil {
			return nil, nil, fmt.Errorf("manual pitch: %w", err)
		}
		contour, err := manual.Curve(morae, timings, durationMS)
		if err != nil {
			return nil, nil, fmt.Errorf("manual pitch: %w", err)
		}
		if contour != nil {
			manualCurve = &FrameCurve{FrameMS: contour.FrameMS, Cents: contour.Cents}
		}
	}

	moraOffsetAt := func(ms float64) float64 {
		offset := 0.0
		for index, mora := range utterance.AnalysisCache.Morae {
			if mora.Pause {
				continue
			}
			offset = 0
			if index < len(utterance.AutomaticPitchPoints) {
				offset = utterance.AutomaticPitchPoints[index]
			}
			if timings[index].StartMS+timings[index].DurationMS > ms {
				break
			}
		}
		return offset
	}
	centsAt := func(ms float64) float64 {
		cents := float64(tone*100) + curveCentsAt(curve, ms) + curveCentsAt(manualCurve, ms)
		if curve == nil {
			cents += moraOffsetAt(ms)
		}
		return cents
	}
	return timings, centsAt, nil
}

func firstLine(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.IndexAny(value, "\n\r"); index >= 0 {
		value = strings.TrimSpace(value[:index])
	}
	if value == "" {
		return "New Part"
	}
	return value
}

// exportLyricはモーラをUSTXの歌詞へ変換する。長音(ー)は前の母音への
// 拡張ノート(+おなど)にし、促音(っ)はそのまま出力する。
func exportLyric(mora UtauTTSMora, notes []USTXNote) string {
	if mora.Mora != "ー" {
		return mora.Mora
	}
	switch mora.Vowel {
	case "a":
		return "+あ"
	case "i":
		return "+い"
	case "u":
		return "+う"
	case "e":
		return "+え"
	case "o":
		return "+お"
	}
	if len(notes) > 0 {
		runes := []rune(notes[len(notes)-1].Lyric)
		if len(runes) > 0 && runes[len(runes)-1] != '+' {
			return "+" + string(runes[len(runes)-1])
		}
	}
	return "+"
}

func ToneToMIDI(tone string) (int, error) {
	tone = strings.TrimSpace(tone)
	if number, err := strconv.Atoi(tone); err == nil {
		if number < 0 || number > 127 {
			return 0, fmt.Errorf("midi note %d out of range", number)
		}
		return number, nil
	}
	if len(tone) < 2 {
		return 0, fmt.Errorf("expected note name like C4")
	}
	letter := strings.ToUpper(tone[:1])
	semitone, ok := midiSemitones[letter]
	if !ok {
		return 0, fmt.Errorf("unknown note letter %q", letter)
	}
	rest := tone[1:]
	switch {
	case strings.HasPrefix(rest, "#"):
		semitone++
		rest = rest[1:]
	case strings.HasPrefix(rest, "b"):
		semitone--
		rest = rest[1:]
	}
	octave, err := strconv.Atoi(rest)
	if err != nil {
		return 0, fmt.Errorf("invalid octave in %q", tone)
	}
	midi := (octave+1)*12 + semitone
	if midi < 0 || midi > 127 {
		return 0, fmt.Errorf("note %q out of MIDI range", tone)
	}
	return midi, nil
}

var midiSemitones = map[string]int{
	"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11,
}

const ustxResolution = 480

type USTXProject struct {
	Name           string              `yaml:"name"`
	Comment        string              `yaml:"comment,omitempty"`
	OutputDir      string              `yaml:"output_dir,omitempty"`
	CacheDir       string              `yaml:"cache_dir,omitempty"`
	USTXVersion    string              `yaml:"ustx_version"`
	BPM            float64             `yaml:"bpm,omitempty"`
	BeatPerBar     int                 `yaml:"beat_per_bar,omitempty"`
	BeatUnit       int                 `yaml:"beat_unit,omitempty"`
	Resolution     int                 `yaml:"resolution,omitempty"`
	TimeSignatures []USTXTimeSignature `yaml:"time_signatures,omitempty"`
	Tempos         []USTXTempo         `yaml:"tempos,omitempty"`
	Expressions    map[string]USTXExpr `yaml:"expressions,omitempty"`
	ExpSelectors   []string            `yaml:"exp_selectors,omitempty"`
	ExpPrimary     *int                `yaml:"exp_primary,omitempty"`
	ExpSecondary   *int                `yaml:"exp_secondary,omitempty"`
	Key            *int                `yaml:"key,omitempty"`
	Tracks         []USTXTrack         `yaml:"tracks,omitempty"`
	VoiceParts     []USTXVoicePart     `yaml:"voice_parts,omitempty"`
	WaveParts      []any               `yaml:"wave_parts,omitempty"`
}

type USTXTimeSignature struct {
	BarPosition int `yaml:"bar_position"`
	BeatPerBar  int `yaml:"beat_per_bar"`
	BeatUnit    int `yaml:"beat_unit"`
}

type USTXTempo struct {
	Position int     `yaml:"position"`
	BPM      float64 `yaml:"bpm"`
}

type USTXExpr struct {
	Name         string   `yaml:"name"`
	Abbr         string   `yaml:"abbr"`
	Type         string   `yaml:"type"`
	Min          float64  `yaml:"min"`
	Max          float64  `yaml:"max"`
	DefaultValue float64  `yaml:"default_value"`
	IsFlag       bool     `yaml:"is_flag"`
	Flag         string   `yaml:"flag,omitempty"`
	Options      []string `yaml:"options,omitempty"`
	// SkipOutputIfDefaultは既定値のノートでフラグを書かない（OpenUtauのskipOutputIfDefault）。
	SkipOutputIfDefault bool `yaml:"skip_output_if_default,omitempty"`
}

// MarshalYAMLはOptions型の表情定義で空配列を省略せず options: [] を出力する。
// OpenUtauはoptionsが欠落するとnullのまま読み込み、ピアノロール起動時にNullReferenceExceptionになる。
func (e USTXExpr) MarshalYAML() (any, error) {
	if e.Type == "Options" || e.Options != nil {
		opts := e.Options
		if opts == nil {
			opts = []string{}
		}
		return struct {
			Name                string   `yaml:"name"`
			Abbr                string   `yaml:"abbr"`
			Type                string   `yaml:"type"`
			Min                 float64  `yaml:"min"`
			Max                 float64  `yaml:"max"`
			DefaultValue        float64  `yaml:"default_value"`
			IsFlag              bool     `yaml:"is_flag"`
			Flag                string   `yaml:"flag,omitempty"`
			Options             []string `yaml:"options"`
			SkipOutputIfDefault bool     `yaml:"skip_output_if_default,omitempty"`
		}{
			Name:                e.Name,
			Abbr:                e.Abbr,
			Type:                e.Type,
			Min:                 e.Min,
			Max:                 e.Max,
			DefaultValue:        e.DefaultValue,
			IsFlag:              e.IsFlag,
			Flag:                e.Flag,
			Options:             opts,
			SkipOutputIfDefault: e.SkipOutputIfDefault,
		}, nil
	}
	return struct {
		Name                string  `yaml:"name"`
		Abbr                string  `yaml:"abbr"`
		Type                string  `yaml:"type"`
		Min                 float64 `yaml:"min"`
		Max                 float64 `yaml:"max"`
		DefaultValue        float64 `yaml:"default_value"`
		IsFlag              bool    `yaml:"is_flag"`
		Flag                string  `yaml:"flag,omitempty"`
		SkipOutputIfDefault bool    `yaml:"skip_output_if_default,omitempty"`
	}{
		Name:                e.Name,
		Abbr:                e.Abbr,
		Type:                e.Type,
		Min:                 e.Min,
		Max:                 e.Max,
		DefaultValue:        e.DefaultValue,
		IsFlag:              e.IsFlag,
		Flag:                e.Flag,
		SkipOutputIfDefault: e.SkipOutputIfDefault,
	}, nil
}

type USTXTrack struct {
	TrackName        string                `yaml:"track_name,omitempty"`
	TrackColor       string                `yaml:"track_color,omitempty"`
	VoiceColors      []string              `yaml:"voice_color_names,omitempty"`
	Singer           string                `yaml:"singer,omitempty"`
	Phonemizer       string                `yaml:"phonemizer,omitempty"`
	RendererSettings *USTXRendererSettings `yaml:"renderer_settings,omitempty"`
	Mute             bool                  `yaml:"mute"`
	Solo             bool                  `yaml:"solo"`
	Volume           float64               `yaml:"volume"`
	TrackExps        []any                 `yaml:"track_expressions,omitempty"`
}

type USTXRendererSettings struct {
	Renderer  string `yaml:"renderer,omitempty"`
	Resampler string `yaml:"resampler,omitempty"`
	Wavtool   string `yaml:"wavtool,omitempty"`
}

type USTXVoicePart struct {
	Name     string     `yaml:"name"`
	Comment  string     `yaml:"comment,omitempty"`
	TrackNo  int        `yaml:"track_no"`
	Position int        `yaml:"position"`
	Notes    []USTXNote `yaml:"notes"`
	Curves   []any      `yaml:"curves,omitempty"`
}

type USTXNote struct {
	Position           int         `yaml:"position"`
	Duration           int         `yaml:"duration"`
	Tone               int         `yaml:"tone"`
	Lyric              string      `yaml:"lyric"`
	Pitch              USTXPitch   `yaml:"pitch,omitempty"`
	Vibrato            USTXVibrato `yaml:"vibrato,omitempty"`
	PhonemeExpressions []any       `yaml:"phoneme_expressions,omitempty"`
	PhonemeOverrides   []any       `yaml:"phoneme_overrides,omitempty"`
}

type USTXPitch struct {
	Data      []USTXPitchPoint `yaml:"data"`
	SnapFirst bool             `yaml:"snap_first"`
}

type USTXPitchPoint struct {
	X     float64 `yaml:"x"`
	Y     float64 `yaml:"y"`
	Shape string  `yaml:"shape"`
}

type USTXVibrato struct {
	Length float64 `yaml:"length"`
	Period float64 `yaml:"period"`
	Depth  float64 `yaml:"depth"`
	In     float64 `yaml:"in"`
	Out    float64 `yaml:"out"`
	Shift  float64 `yaml:"shift"`
	Drift  float64 `yaml:"drift"`
}

type USTXPhonemeExpression struct {
	Index int     `yaml:"index"`
	Abbr  string  `yaml:"abbr"`
	Value float64 `yaml:"value"`
}

type USTXPhonemeOverride struct {
	Index         int      `yaml:"index"`
	PreutterDelta *float64 `yaml:"preutter_delta,omitempty"`
	OverlapDelta  *float64 `yaml:"overlap_delta,omitempty"`
}

func buildNoteFlagExpressions(rawFlags string, descriptors []flags.Descriptor, expressions map[string]USTXExpr) []any {
	// 同じフラグが2度あれば後を使う（UTAUの解釈と同じ）。
	set := flags.MergeSets(descriptors, flags.ParseWithDescriptors(rawFlags, descriptors))
	var out []any
	for _, entry := range set.Entries {
		abbr, value, ok := ensureUSTXFlagExpression(expressions, entry, descriptors)
		if !ok {
			continue
		}
		out = append(out, USTXPhonemeExpression{Index: 0, Abbr: abbr, Value: value})
	}
	return out
}

func ensureUSTXFlagExpression(expressions map[string]USTXExpr, entry flags.Entry, descriptors []flags.Descriptor) (string, float64, bool) {
	if entry.Key == "" {
		return "", 0, false
	}
	// OpenUtauの既定の式はg・B・Hを数値で持つ。
	if entry.HasValue {
		switch entry.Key {
		case "g":
			return "gen", float64(entry.Value), true
		case "B":
			return "bre", float64(entry.Value), true
		case "H":
			return "lpf", float64(entry.Value), true
		}
	}
	text := entry.String()
	for abbr, expr := range expressions {
		if !expr.IsFlag {
			continue
		}
		if expr.Type == "Options" {
			if index := slices.Index(expr.Options, text); index > 0 {
				return abbr, float64(index), true
			}
		}
		if expr.Type == "Numerical" && expr.Flag == entry.Key && entry.HasValue {
			return abbr, float64(entry.Value), true
		}
	}
	var desc *flags.Descriptor
	for i := range descriptors {
		if slices.Contains(descriptors[i].Keys(), entry.Key) {
			desc = &descriptors[i]
			break
		}
	}
	abbr := strings.ToLower(entry.Key)
	if desc != nil && desc.Abbr != "" {
		abbr = strings.ToLower(desc.Abbr)
	}
	for {
		if _, clash := expressions[abbr]; !clash {
			break
		}
		abbr = "f_" + abbr
	}
	name := entry.Key
	if desc != nil && desc.Name != "" {
		name = desc.Name
	}
	if desc != nil && desc.Type == "options" {
		if index := slices.Index(desc.Options, text); index >= 0 {
			expressions[abbr] = USTXExpr{
				Name: name, Abbr: abbr, Type: "Options", Min: 0, Max: float64(len(desc.Options) - 1),
				DefaultValue: float64(max(0, slices.Index(desc.Options, ""))),
				IsFlag:       true, Options: append([]string(nil), desc.Options...),
			}
			return abbr, float64(index), true
		}
	}
	// 値のないフラグは、OpenUtauでは空と自身の2択のOptionsで表す。
	if !entry.HasValue {
		expressions[abbr] = USTXExpr{
			Name: name, Abbr: abbr, Type: "Options", Min: 0, Max: 1, DefaultValue: 0,
			IsFlag: true, Options: []string{"", entry.Key},
		}
		return abbr, 1, true
	}
	expr := USTXExpr{
		Name: name, Abbr: abbr, Type: "Numerical", Min: -100, Max: 100,
		IsFlag: true, Flag: entry.Key, SkipOutputIfDefault: true,
	}
	if desc != nil && desc.Type == "numerical" {
		expr.Min, expr.Max, expr.DefaultValue = desc.Min, desc.Max, desc.Default
	}
	expr.Min = math.Min(expr.Min, float64(entry.Value))
	expr.Max = math.Max(expr.Max, float64(entry.Value))
	expressions[abbr] = expr
	return abbr, float64(entry.Value), true
}

func defaultUSTXExpressions() map[string]USTXExpr {
	return map[string]USTXExpr{
		"dyn":  {Name: "dynamics (curve)", Abbr: "dyn", Type: "Curve", Min: -240, Max: 120, DefaultValue: 0},
		"pitd": {Name: "pitch deviation (curve)", Abbr: "pitd", Type: "Curve", Min: -1200, Max: 1200, DefaultValue: 0},
		"clr":  {Name: "voice color", Abbr: "clr", Type: "Options", Min: 0, Max: -1, DefaultValue: 0, Options: []string{}},
		"eng":  {Name: "resampler engine", Abbr: "eng", Type: "Options", Min: 0, Max: 1, DefaultValue: 0, Options: []string{"", "worldline"}},
		"vel":  {Name: "velocity", Abbr: "vel", Type: "Numerical", Min: 0, Max: 200, DefaultValue: 100},
		"vol":  {Name: "volume", Abbr: "vol", Type: "Numerical", Min: 0, Max: 200, DefaultValue: 100},
		"atk":  {Name: "attack", Abbr: "atk", Type: "Numerical", Min: 0, Max: 200, DefaultValue: 100},
		"dec":  {Name: "decay", Abbr: "dec", Type: "Numerical", Min: 0, Max: 100, DefaultValue: 0},
		"gen":  {Name: "gender", Abbr: "gen", Type: "Numerical", Min: -100, Max: 100, DefaultValue: 0, IsFlag: true, Flag: "g"},
		"genc": {Name: "gender (curve)", Abbr: "genc", Type: "Curve", Min: -100, Max: 100, DefaultValue: 0},
		"bre":  {Name: "breath", Abbr: "bre", Type: "Numerical", Min: 0, Max: 100, DefaultValue: 0, IsFlag: true, Flag: "B"},
		"brec": {Name: "breathiness (curve)", Abbr: "brec", Type: "Curve", Min: -100, Max: 100, DefaultValue: 0},
		"lpf":  {Name: "lowpass", Abbr: "lpf", Type: "Numerical", Min: 0, Max: 100, DefaultValue: 0, IsFlag: true, Flag: "H"},
		"mod":  {Name: "modulation", Abbr: "mod", Type: "Numerical", Min: 0, Max: 100, DefaultValue: 0},
		"alt":  {Name: "alternate", Abbr: "alt", Type: "Numerical", Min: 0, Max: 16, DefaultValue: 0},
		"shft": {Name: "tone shift", Abbr: "shft", Type: "Numerical", Min: -36, Max: 36, DefaultValue: 0},
		"shfc": {Name: "tone shift (curve)", Abbr: "shfc", Type: "Curve", Min: -1200, Max: 1200, DefaultValue: 0},
		"tenc": {Name: "tension (curve)", Abbr: "tenc", Type: "Curve", Min: -100, Max: 100, DefaultValue: 0},
		"voic": {Name: "voicing (curve)", Abbr: "voic", Type: "Curve", Min: 0, Max: 100, DefaultValue: 100},
	}
}
