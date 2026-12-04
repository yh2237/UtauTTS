package openutau

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"gopkg.in/yaml.v3"
)

// 1発話を1パート、音源ごとに1トラック、モーラごとに1ノートへ対応付ける。

const utauTTSProjectFormat = "utautts-project"

type UtauTTSProjectSettings struct {
	RendererID string `json:"renderer_id,omitempty"`
	Resampler  string `json:"resampler,omitempty"`
	Wavtool    string `json:"wavtool,omitempty"`
	Flags      string `json:"flags,omitempty"`
}

type UtauTTSPhonemeOverride struct {
	UnitIndex int    `json:"unit_index"`
	Flags     string `json:"flags,omitempty"`
}

type UtauTTSProject struct {
	Format          string                  `json:"format"`
	FormatVersion   int                     `json:"format_version"`
	AppVersion      string                  `json:"app_version,omitempty"`
	ProjectSettings *UtauTTSProjectSettings `json:"project_settings,omitempty"`
	Utterances      []UtauTTSUtterance      `json:"utterances"`
	SelectedIndex   int                     `json:"selected_index,omitempty"`
}

type UtauTTSUtterance struct {
	Text                 string                   `json:"text"`
	VoicebankID          string                   `json:"voicebank_id"`
	Language             string                   `json:"language,omitempty"`
	Phonemizer           string                   `json:"phonemizer,omitempty"`
	Method               string                   `json:"method,omitempty"`
	ModelID              string                   `json:"model_id,omitempty"`
	RendererID           string                   `json:"renderer_id,omitempty"`
	Resampler            string                   `json:"resampler,omitempty"`
	Wavtool              string                   `json:"wavtool,omitempty"`
	Flags                string                   `json:"flags,omitempty"`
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
	// Curvesは保存済みの自動曲線がない発話に使うフレーム輪郭。
	// どちらもなければモーラ単位の値を使う。
	Curves []FrameCurve
}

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
	msToTicks := func(ms float64) int {
		return int(math.Round(ms * float64(ustxResolution) / (60000.0 / opts.BPM)))
	}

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

	trackByVoicebank := make(map[string]int)
	nextPartPosition := 0
	for utteranceIndex, utterance := range project.Utterances {
		if !hasVoicedMora(utterance) {
			continue
		}
		var curve *FrameCurve
		if utteranceIndex < len(opts.Curves) {
			curve = &opts.Curves[utteranceIndex]
			if curve.FrameMS <= 0 || len(curve.Cents) == 0 {
				curve = nil
			}
		}
		if len(utterance.AutomaticFramePitch) > 0 {
			frameMS := utterance.AutomaticFrameMS
			if frameMS <= 0 {
				frameMS = 10
			}
			curve = &FrameCurve{FrameMS: frameMS, Cents: utterance.AutomaticFramePitch}
		}
		effectiveRenderer := utterance.RendererID
		effectiveResampler := utterance.Resampler
		effectiveWavtool := utterance.Wavtool
		projectFlags := ""
		if project.ProjectSettings != nil {
			if effectiveRenderer == "" {
				effectiveRenderer = project.ProjectSettings.RendererID
			}
			if effectiveResampler == "" {
				effectiveResampler = project.ProjectSettings.Resampler
			}
			if effectiveWavtool == "" {
				effectiveWavtool = project.ProjectSettings.Wavtool
			}
			projectFlags = project.ProjectSettings.Flags
		}

		voicebank := utterance.VoicebankID
		trackIndex, ok := trackByVoicebank[voicebank]
		if !ok {
			trackIndex = len(document.Tracks)
			trackByVoicebank[voicebank] = trackIndex
			track := USTXTrack{
				TrackName:   voicebank,
				Singer:      voicebank,
				Phonemizer:  "OpenUtau.Core.DefaultPhonemizer",
				TrackColor:  "Blue",
				VoiceColors: []string{""},
			}
			if strings.EqualFold(effectiveRenderer, "classic") {
				track.RendererSettings = &USTXRendererSettings{
					Renderer:  "CLASSIC",
					Resampler: effectiveResampler,
					Wavtool:   effectiveWavtool,
				}
			}
			document.Tracks = append(document.Tracks, track)
		}

		part, err := utteranceToVoicePart(utterance, projectFlags, document.Expressions, trackIndex, msToTicks, curve)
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

func hasVoicedMora(utterance UtauTTSUtterance) bool {
	for _, mora := range utterance.AnalysisCache.Morae {
		if !mora.Pause && mora.Mora != "" {
			return true
		}
	}
	return false
}

func utteranceToVoicePart(utterance UtauTTSUtterance, projectFlags string, expressions map[string]USTXExpr, trackIndex int, msToTicks func(float64) int, curve *FrameCurve) (USTXVoicePart, error) {
	tone, err := ToneToMIDI(utterance.Tone)
	if err != nil {
		return USTXVoicePart{}, err
	}
	part := USTXVoicePart{
		Name:     firstLine(utterance.Text),
		Comment:  utterance.AnalysisCache.Reading,
		TrackNo:  trackIndex,
		Position: 0,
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
			return USTXVoicePart{}, fmt.Errorf("manual pitch: %w", err)
		}
		contour, err := manual.Curve(morae, timings, durationMS)
		if err != nil {
			return USTXVoicePart{}, fmt.Errorf("manual pitch: %w", err)
		}
		if contour != nil {
			manualCurve = &FrameCurve{FrameMS: contour.FrameMS, Cents: contour.Cents}
		}
	}

	baseFlags := flags.Merge(projectFlags, utterance.Flags)
	unitFlagsByIndex := make(map[int]string, len(utterance.PhonemeOverrides))
	for _, ov := range utterance.PhonemeOverrides {
		if strings.TrimSpace(ov.Flags) != "" {
			unitFlagsByIndex[ov.UnitIndex] = ov.Flags
		}
	}

	for index, mora := range utterance.AnalysisCache.Morae {
		if mora.Pause {
			continue
		}
		positionMS := timings[index].StartMS
		durationMS := timings[index].DurationMS
		positionTicks := msToTicks(positionMS)
		durationTicks := msToTicks(durationMS)

		automaticOffset := 0.0
		if curve == nil && index < len(utterance.AutomaticPitchPoints) {
			automaticOffset = utterance.AutomaticPitchPoints[index]
		}
		var pitchData []USTXPitchPoint
		if curve != nil || manualCurve != nil {
			// 発話全体のフレーム時刻を保ち、ノート境界でも曲線を切り落とさない。
			span := math.Max(1, durationMS)
			times := []float64{0, span}
			for _, source := range []*FrameCurve{curve, manualCurve} {
				if source == nil {
					continue
				}
				for frame := int(math.Floor(positionMS/source.FrameMS)) + 1; ; frame++ {
					t := float64(frame)*source.FrameMS - positionMS
					if t >= span {
						break
					}
					times = append(times, t)
				}
			}
			sort.Float64s(times)
			for _, t := range times {
				if len(pitchData) > 0 && math.Abs(pitchData[len(pitchData)-1].X-t) < 1e-9 {
					continue
				}
				cents := curveCentsAt(curve, positionMS+t) + curveCentsAt(manualCurve, positionMS+t) + automaticOffset
				pitchData = append(pitchData, USTXPitchPoint{X: t, Y: cents / 10, Shape: "l"})
			}
		} else {
			pitchData = []USTXPitchPoint{
				{X: 0, Y: automaticOffset / 10, Shape: "io"},
				{X: durationMS, Y: automaticOffset / 10, Shape: "io"},
			}
		}
		// USTXのピッチ形式: Xはノート先頭からのms、Yは0.1半音単位。
		// snap_firstをfalseにしないとOpenUtauが先頭値を0へ戻す。
		noteFlags := flags.Merge(baseFlags, unitFlagsByIndex[index])
		note := USTXNote{
			Position: positionTicks,
			Duration: durationTicks,
			Tone:     tone,
			Lyric:    exportLyric(mora, part.Notes),
			Vibrato:  USTXVibrato{Length: 0, Period: 175, Depth: 25, In: 10, Out: 10, Shift: 0, Drift: 0},
			Pitch: USTXPitch{
				Data:      pitchData,
				SnapFirst: false,
			},
			PhonemeExpressions: buildNoteFlagExpressions(noteFlags, expressions),
		}
		part.Notes = append(part.Notes, note)
	}
	if len(part.Notes) == 0 {
		return USTXVoicePart{}, fmt.Errorf("no notes to export")
	}
	return part, nil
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

func buildNoteFlagExpressions(rawFlags string, expressions map[string]USTXExpr) []any {
	tokens := flags.Parse(rawFlags)
	if len(tokens) == 0 {
		return nil
	}
	var out []any
	for _, tok := range tokens {
		abbr, value, ok := ensureUSTXFlagExpression(expressions, tok)
		if !ok {
			continue
		}
		out = append(out, USTXPhonemeExpression{
			Index: 0,
			Abbr:  abbr,
			Value: value,
		})
	}
	return out
}

func ensureUSTXFlagExpression(expressions map[string]USTXExpr, tok flags.Entry) (string, float64, bool) {
	if tok.Key == "" {
		return "", 0, false
	}
	switch tok.Key {
	case "g":
		if !tok.HasValue {
			return "", 0, false
		}
		return "gen", float64(tok.Value), true
	case "B":
		if !tok.HasValue {
			return "", 0, false
		}
		return "bre", float64(tok.Value), true
	case "H":
		if !tok.HasValue {
			return "", 0, false
		}
		return "lpf", float64(tok.Value), true
	}
	for abbr, expr := range expressions {
		if expr.IsFlag && expr.Flag == tok.Key {
			if tok.HasValue {
				return abbr, float64(tok.Value), true
			}
			return abbr, 1, true
		}
	}
	abbr := strings.ToLower(tok.Key)
	if _, clash := expressions[abbr]; clash {
		abbr = "f_" + abbr
	}
	expr := USTXExpr{
		Name:   tok.Key,
		Abbr:   abbr,
		Type:   "Numerical",
		Min:    -100,
		Max:    100,
		IsFlag: true,
		Flag:   tok.Key,
	}
	for _, desc := range flags.WorldDescriptors() {
		if desc.Flag == tok.Key {
			expr.Name = desc.Name
			expr.Min = desc.Min
			expr.Max = desc.Max
			expr.DefaultValue = desc.Default
			break
		}
	}
	if !tok.HasValue {
		expr.Min = 0
		expr.Max = 1
		expr.DefaultValue = 0
		expressions[abbr] = expr
		return abbr, 1, true
	}
	if float64(tok.Value) < expr.Min {
		expr.Min = float64(tok.Value)
	}
	if float64(tok.Value) > expr.Max {
		expr.Max = float64(tok.Value)
	}
	expressions[abbr] = expr
	return abbr, float64(tok.Value), true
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
