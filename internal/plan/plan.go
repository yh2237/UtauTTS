package plan

import (
	"fmt"
	"math"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

const Version = 33

// 合成・プレビュー・manifestで共有する長さの既定値。
const (
	DefaultMoraDurationMS  = 120.0
	DefaultPauseDurationMS = 180.0
)

type Config struct {
	PauseDurationSet bool
	MoraDurationMS   float64
	PauseDurationMS  float64
	PauseContext     bool
	// PauseContextStrengthはポーズ長補正の強度。0は既定1.0、負値は恒等。
	PauseContextStrength float64
	MoraDurationsMS      []float64
	// PhoneWeightsはモーラ内の音素時間比。nilなら既存の固定重みを使う。
	PhoneWeights       [][]float64
	PhoneWeightsSource string
	Predictions        []prosody.Prediction
	Tone               string
	Color              string
	AliasPolicy        voicebank.AliasPolicy
	MetadataOnly       bool
	// 日本語の全モーラで原音プロファイルを取得する。
	StretchAdapt bool

	PhoneLengthsMS [][]float64
}

type Plan struct {
	SingleCV             bool               `json:"single_cv,omitempty"`
	PhoneTimings         []PhoneTiming      `json:"phone_timings,omitempty"`
	PhoneTimingSource    string             `json:"phone_timing_source,omitempty"`
	Version              int                `json:"version"`
	Voicebank            string             `json:"voicebank"`
	Text                 string             `json:"text,omitempty"`
	Reading              string             `json:"reading"`
	Language             string             `json:"language,omitempty"`
	Phonemizer           string             `json:"phonemizer,omitempty"`
	Tone                 string             `json:"tone,omitempty"`
	Color                string             `json:"color,omitempty"`
	SelectionMode        string             `json:"selection_mode"`
	AliasPolicy          string             `json:"alias_policy"`
	RequestedAliasPolicy string             `json:"requested_alias_policy,omitempty"`
	JoinCostMode         string             `json:"join_cost_mode"`
	CVVCTiming           string             `json:"cvvc_timing,omitempty"`
	CVVCTransitionGain   float64            `json:"cvvc_transition_gain"`
	CVVCPreBoundaryFade  bool               `json:"cvvc_pre_boundary_fade,omitempty"`
	LeadingMarginMS      float64            `json:"leading_margin_ms,omitempty"`
	DurationMS           float64            `json:"duration_ms"`
	Units                []Unit             `json:"units"`
	Morae                []linguistics.Mora `json:"linguistic_units,omitempty"`

	MoraTimings []prosody.MoraTiming `json:"-"`
}

func (p *Plan) PhoneAligned() bool { return p.MoraTimings != nil }

// Cloneはレンダラー用の独立したコピーを返す。診断結果を選択計画へ戻さない。
func Clone(source *Plan) *Plan {
	if source == nil {
		return nil
	}
	result := *source
	result.PhoneTimings = append([]PhoneTiming(nil), source.PhoneTimings...)
	result.Units = append([]Unit(nil), source.Units...)
	for index := range result.Units {
		result.Units[index].SpeechSourceAnchorsMS = append([]float64(nil), source.Units[index].SpeechSourceAnchorsMS...)
		result.Units[index].SpeechTargetAnchorsMS = append([]float64(nil), source.Units[index].SpeechTargetAnchorsMS...)
		if source.Units[index].SourceFixedMS != nil {
			fixed := *source.Units[index].SourceFixedMS
			result.Units[index].SourceFixedMS = &fixed
		}
		if source.Units[index].Join != nil {
			join := *source.Units[index].Join
			result.Units[index].Join = &join
		}
		result.Units[index].CodaPhones = append([]string(nil), source.Units[index].CodaPhones...)
		result.Units[index].CVTimingWarnings = append([]string(nil), source.Units[index].CVTimingWarnings...)
		if source.Units[index].SpeechProfile != nil {
			profile := *source.Units[index].SpeechProfile
			result.Units[index].SpeechProfile = &profile
		}
		result.Units[index].EntryValidation = append([]string(nil), source.Units[index].EntryValidation...)
		result.Units[index].CandidateRejections = append([]voicebank.CandidateRejection(nil), source.Units[index].CandidateRejections...)
	}
	if source.Morae != nil {
		result.Morae = make([]linguistics.Mora, len(source.Morae))
		for index, mora := range source.Morae {
			result.Morae[index] = cloneMora(mora)
		}
	}
	return &result
}

func cloneMora(mora linguistics.Mora) linguistics.Mora {
	mora.Phones = append([]linguistics.Phone(nil), mora.Phones...)
	return mora
}

type WorldRenderMode string

const (
	WorldRenderModeAdaptive      WorldRenderMode = "adaptive"
	WorldRenderModeV13Compatible WorldRenderMode = "v1.3-compatible"
)

type Unit struct {
	originalTiming    *SourceTiming
	PlacementOverride bool `json:"-"`
	// 原音の固定部と単位開始からの目標母音時刻を分ける。
	SourceFixedMS           *float64                       `json:"source_fixed_ms,omitempty"`
	SpeechMapping           string                         `json:"speech_mapping,omitempty"`
	SpeechSourceAnchorsMS   []float64                      `json:"speech_source_anchors_ms,omitempty"`
	SpeechTargetAnchorsMS   []float64                      `json:"speech_target_anchors_ms,omitempty"`
	CodaPhones              []string                       `json:"coda_phones,omitempty"`
	CodaBoundaryLimited     bool                           `json:"coda_boundary_limited,omitempty"`
	CodaClosureMS           float64                        `json:"coda_closure_ms,omitempty"`
	CodaReleaseMS           float64                        `json:"coda_release_ms,omitempty"`
	CodaReleaseSeparated    bool                           `json:"coda_release_separated,omitempty"`
	WorldRenderMode         WorldRenderMode                `json:"world_render_mode,omitempty"`
	WorldRenderReason       string                         `json:"world_render_reason,omitempty"`
	WorldGapRepairEligible  bool                           `json:"world_gap_repair_eligible,omitempty"`
	WorldGapRepairReason    string                         `json:"world_gap_repair_reason,omitempty"`
	SpeechRetimeApplied     bool                           `json:"speech_retime_applied,omitempty"`
	SpeechJoinApplied       bool                           `json:"speech_join_applied,omitempty"`
	StopBurstApplied        bool                           `json:"stop_burst_applied,omitempty"`
	StopBurstGain           float64                        `json:"stop_burst_gain,omitempty"`
	StopBurstReason         string                         `json:"stop_burst_reason,omitempty"`
	CVTimingApplied         bool                           `json:"cv_timing_applied,omitempty"`
	CVTimingWarnings        []string                       `json:"cv_timing_warnings,omitempty"`
	StretchAdapted          bool                           `json:"stretch_adapted,omitempty"`
	StretchLimitReason      string                         `json:"stretch_limit_reason,omitempty"`
	SpeechProfile           *voicebank.SpeechProfile       `json:"speech_profile,omitempty"`
	Position                int                            `json:"position"`
	Role                    string                         `json:"role"`
	ParentPosition          int                            `json:"parent_position,omitempty"`
	TransitionFrom          string                         `json:"transition_from,omitempty"`
	TransitionTo            string                         `json:"transition_to,omitempty"`
	Mora                    string                         `json:"mora"`
	Alias                   string                         `json:"alias"`
	Source                  string                         `json:"source"`
	Silent                  bool                           `json:"silent,omitempty"`
	LongUnitGroup           int                            `json:"long_unit_group,omitempty"`
	LongUnitSize            int                            `json:"long_unit_size,omitempty"`
	OtoPath                 string                         `json:"oto_path"`
	OtoLine                 int                            `json:"oto_line"`
	NoteStartMS             float64                        `json:"note_start_ms"`
	ClosureMS               float64                        `json:"closure_ms,omitempty"`
	DurationMS              float64                        `json:"duration_ms"`
	Join                    *Join                          `json:"join,omitempty"`
	OffsetMS                float64                        `json:"offset_ms"`
	ConsonantMS             float64                        `json:"consonant_ms"`
	CutoffMS                float64                        `json:"cutoff_ms"`
	PreutteranceMS          float64                        `json:"preutterance_ms"`
	OverlapMS               float64                        `json:"overlap_ms"`
	PitchFactor             float64                        `json:"pitch_factor"`
	EnergyFactor            float64                        `json:"energy_factor"`
	ResamplerVolume         int                            `json:"resampler_volume,omitempty"`
	ResamplerVolumeOverride bool                           `json:"-"`
	Pan                     int                            `json:"pan,omitempty"`
	Flags                   string                         `json:"flags,omitempty"`
	EffectiveFlags          string                         `json:"effective_flags,omitempty"`
	TimingScale             float64                        `json:"timing_scale"`
	EffectivePreutteranceMS float64                        `json:"effective_preutterance_ms"`
	EffectiveConsonantMS    float64                        `json:"effective_consonant_ms"`
	EffectiveOverlapMS      float64                        `json:"effective_overlap_ms"`
	SourceF0Hz              float64                        `json:"source_f0_hz,omitempty"`
	TargetF0Hz              float64                        `json:"target_f0_hz,omitempty"`
	IntonationFactor        float64                        `json:"intonation_factor"`
	CandidateCount          int                            `json:"candidate_count"`
	TargetScore             float64                        `json:"target_score"`
	JoinScore               float64                        `json:"join_score"`
	TransitionJoinScore     float64                        `json:"transition_join_score,omitempty"`
	PathScore               float64                        `json:"path_score"`
	AliasKind               string                         `json:"alias_kind,omitempty"`
	FallbackTier            int                            `json:"fallback_tier"`
	SubbankID               string                         `json:"subbank_id,omitempty"`
	Color                   string                         `json:"color,omitempty"`
	RequestedTone           string                         `json:"requested_tone,omitempty"`
	ResolvedTone            string                         `json:"resolved_tone,omitempty"`
	EntryStatus             string                         `json:"entry_status,omitempty"`
	EntryValidation         []string                       `json:"entry_validation,omitempty"`
	CandidateRejections     []voicebank.CandidateRejection `json:"candidate_rejections,omitempty"`
}

func Build(bank *voicebank.Bank, reading string, morae []linguistics.Mora, selections []voicebank.Selection, cfg Config) (*Plan, error) {
	if math.IsNaN(cfg.MoraDurationMS) || math.IsInf(cfg.MoraDurationMS, 0) {
		return nil, fmt.Errorf("mora duration must be finite, got %v", cfg.MoraDurationMS)
	}
	if math.IsNaN(cfg.PauseDurationMS) || math.IsInf(cfg.PauseDurationMS, 0) {
		return nil, fmt.Errorf("pause duration must be finite, got %v", cfg.PauseDurationMS)
	}
	if cfg.MoraDurationMS <= 0 {
		cfg.MoraDurationMS = DefaultMoraDurationMS
	}
	if cfg.PauseDurationMS <= 0 && !cfg.PauseDurationSet {
		cfg.PauseDurationMS = DefaultPauseDurationMS
	}
	for index, duration := range cfg.MoraDurationsMS {
		if math.IsNaN(duration) || math.IsInf(duration, 0) {
			return nil, fmt.Errorf("mora duration at position %d must be finite, got %v", index, duration)
		}
	}
	byPosition := make(map[int]voicebank.Selection, len(selections))
	for _, selection := range selections {
		byPosition[selection.Position] = selection
	}

	aliasPolicy := cfg.AliasPolicy
	if aliasPolicy == "" {
		aliasPolicy = voicebank.AliasPolicyAuto
	}
	result := &Plan{
		CVVCTransitionGain: 1,
		SingleCV:           voicebank.IsSingleCVSelections(selections),
		Version:            Version, Voicebank: bank.Root, Reading: reading,
		Morae: append([]linguistics.Mora(nil), morae...),
		Tone:  cfg.Tone, Color: cfg.Color,
		SelectionMode: "viterbi", AliasPolicy: string(aliasPolicy), JoinCostMode: "handcrafted",
		PhoneTimingSource: cfg.PhoneWeightsSource,
	}
	if cfg.PhoneLengthsMS != nil {
		if err := cfg.placeOnPhones(bank, result, byPosition); err != nil {
			return nil, err
		}
		return result, ValidatePlanDuration(result)
	}
	cursor := 0.0
	for position, mora := range morae {
		prediction := cfg.predictionAt(position)
		duration := cfg.durationAt(morae, position)
		if mora.Pause {
			cursor += duration
			continue
		}
		selection, ok := byPosition[position]
		if !ok {
			return nil, fmt.Errorf("selection missing for mora %q at position %d", mora.Text, position)
		}
		phoneCursor := cursor
		phoneSpans, err := phoneSpansForMora(mora, duration, cfg.PhoneWeights, position)
		if err != nil {
			return nil, err
		}
		for i, phone := range mora.Phones {
			result.PhoneTimings = append(result.PhoneTimings, PhoneTiming{Position: position, Symbol: phone.Symbol, Role: phone.Role, StartMS: phoneCursor, DurationMS: phoneSpans[i]})
			phoneCursor += phoneSpans[i]
		}
		if selection.Transition != nil {
			transition := selection.Transition
			transitionStart, transitionDuration := cursor, cvvcTransitionDuration(transition.Entry, selection.Entry, duration)
			if mora.Language == linguistics.LanguageEnglish && position > 0 && !morae[position-1].Pause && len(result.Units) > 0 {
				if previous := &result.Units[len(result.Units)-1]; previous.DurationMS >= 24 {
					transitionDuration = min(max(12, selection.Entry.Preutterance), previous.DurationMS/2)
					previous.DurationMS -= transitionDuration
					transitionStart -= transitionDuration
				}
			}
			result.Units = append(result.Units, unitFromSelection(transition, position, transitionStart, transitionDuration, prediction, "transition"))
		}
		mainUnit := unitFromSelection(&selection, position, cursor, duration, prediction, "mora")
		if mora.Vowel == "" {
			for _, phone := range mora.Phones {
				if phone.Role == "coda" && phone.Symbol != "" {
					mainUnit.CodaPhones = append(mainUnit.CodaPhones, phone.Symbol)
				}
			}
		}
		cfg.attachProfile(bank, &selection, &mainUnit, mora, result.SingleCV)
		if position < len(cfg.PhoneWeights) && cfg.PhoneWeights[position] != nil {
			applyPhoneTimingAnchor(&mainUnit, mora, phoneSpans)
		}
		mainUnit.TransitionJoinScore = selection.TransitionJoinScore
		if position > 0 && !morae[position-1].Pause && len(selection.Endings) == 0 {
			mainUnit.ClosureMS = standaloneStopClosureMS(mora, &mainUnit)
		}

		advance := duration
		if len(selection.Endings) > 0 {
			phraseFinal := position+1 >= len(morae) || morae[position+1].Pause
			endingDurations, splitMain, appendTotal := endingLayoutForSelection(mora, duration, selection.Endings, phraseFinal)
			totalEnding := 0.0
			for _, d := range endingDurations {
				totalEnding += d
			}
			var endingStart float64
			if appendTotal > 0 {
				internalEnding := totalEnding - appendTotal
				if splitMain && internalEnding > 0 && duration-internalEnding >= 60 {
					mainUnit.DurationMS = duration - internalEnding
				}
				endingStart = cursor + duration - internalEnding
				advance = duration + appendTotal
			} else {
				if splitMain && (duration-totalEnding >= 60 || isEnglishCodaUnit(mora)) {
					mainUnit.DurationMS = duration - totalEnding
				}
				endingStart = cursor + duration - totalEnding
			}
			result.Units = append(result.Units, mainUnit)
			endCursor := endingStart
			for index := range selection.Endings {
				span := endingDurations[index]
				selectedEnding := selection.Endings[index]
				endingUnit := unitFromSelection(&selection.Endings[index], position, endCursor, span, prediction, "ending")
				if len(selectedEnding.CodaPhones) > 0 {
					endingUnit.CodaPhones = append([]string(nil), selectedEnding.CodaPhones...)
				}
				cfg.attachProfile(bank, &selectedEnding, &endingUnit, mora, result.SingleCV)
				result.Units = append(result.Units, endingUnit)
				endCursor += span
			}
		} else {
			result.Units = append(result.Units, mainUnit)
		}
		cursor += advance
	}
	result.DurationMS = cursor
	if err := ValidatePlanDuration(result); err != nil {
		return nil, err
	}
	return result, nil
}

func (cfg Config) predictionAt(position int) prosody.Prediction {
	prediction := prosody.Prediction{PitchFactor: 1, EnergyFactor: 1}
	if position < len(cfg.Predictions) {
		prediction = cfg.Predictions[position]
		if !finite(prediction.PitchFactor) || prediction.PitchFactor <= 0 {
			prediction.PitchFactor = 1
		}
		if !finite(prediction.EnergyFactor) || prediction.EnergyFactor <= 0 {
			prediction.EnergyFactor = 1
		}
	}
	return prediction
}

func (cfg Config) durationAt(morae []linguistics.Mora, position int) float64 {
	if duration, manuallySet := ConfiguredMoraDuration(position, cfg.MoraDurationsMS); manuallySet {
		return duration
	}
	base := DurationFor(morae[position], cfg.MoraDurationMS)
	if morae[position].Pause {
		base = cfg.PauseDurationMS * pauseContextFactor(morae, position, cfg)
	}
	return PredictedDuration(base, cfg.predictionAt(position))
}

const MaxPlanDurationMS = 600000

// ValidatePlanDurationは、合成計画の長さと各原音の配置が上限に収まるか確かめる。
func ValidatePlanDuration(p *Plan) error {
	if p == nil {
		return fmt.Errorf("synthesis plan is empty")
	}
	audible := false
	for _, unit := range p.Units {
		if !unit.Silent {
			audible = true
			break
		}
	}
	if !audible {
		return fmt.Errorf("synthesis plan has no audible units")
	}
	limit := p.DurationMS
	if math.IsNaN(limit) || math.IsInf(limit, 0) || limit < 0 || limit > MaxPlanDurationMS {
		return fmt.Errorf("synthesis duration is outside the supported range: %v ms", p.DurationMS)
	}
	for _, unit := range p.Units {
		earliest := 0.0
		if unit.Role == "transition" {
			earliest = -MaxPlanDurationMS
		}
		if math.IsNaN(unit.NoteStartMS) || math.IsInf(unit.NoteStartMS, 0) || unit.NoteStartMS < earliest || unit.NoteStartMS > MaxPlanDurationMS {
			return fmt.Errorf("unit at position %d starts outside the supported range: %v ms", unit.Position, unit.NoteStartMS)
		}
		if math.IsNaN(unit.DurationMS) || math.IsInf(unit.DurationMS, 0) || unit.DurationMS < 0 || unit.DurationMS > MaxPlanDurationMS {
			return fmt.Errorf("unit at position %d has an invalid duration: %v ms", unit.Position, unit.DurationMS)
		}
		end := unit.NoteStartMS + unit.DurationMS + math.Max(0, unit.PreutteranceMS) + math.Max(0, unit.OverlapMS)
		if math.IsNaN(end) || math.IsInf(end, 0) || end < 0 || end > MaxPlanDurationMS {
			return fmt.Errorf("unit at position %d ends outside the supported range: %v ms", unit.Position, end)
		}
	}
	return nil
}

func phoneSpansForMora(mora linguistics.Mora, duration float64, weights [][]float64, position int) ([]float64, error) {
	if position < 0 || position >= len(weights) || weights[position] == nil {
		return linguistics.PhoneSpans(mora.Phones, duration), nil
	}
	if len(weights[position]) != len(mora.Phones) {
		return nil, fmt.Errorf("phone weights at position %d: got %d values for %d phones", position, len(weights[position]), len(mora.Phones))
	}
	sum := 0.0
	for index, weight := range weights[position] {
		if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 {
			return nil, fmt.Errorf("phone weight at position %d/%d is invalid: %v", position, index, weight)
		}
		sum += weight
	}
	if len(weights[position]) > 0 && (sum <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0)) {
		return nil, fmt.Errorf("phone weights at position %d have no positive value", position)
	}
	return linguistics.PhoneSpansFromWeights(weights[position], duration), nil
}

func applyPhoneTimingAnchor(unit *Unit, mora linguistics.Mora, spans []float64) {
	if unit == nil || len(spans) != len(mora.Phones) || mora.Language == linguistics.LanguageEnglish {
		return
	}
	onsetMS := 0.0
	for index, phone := range mora.Phones {
		if phone.Role == "onset" {
			onsetMS += spans[index]
		}
	}
	if math.IsNaN(onsetMS) || math.IsInf(onsetMS, 0) {
		return
	}
	if onsetMS > 0 && unit.PreutteranceMS > 0 {
		unit.preserveTiming()
		unit.ConsonantMS = unit.PreutteranceMS + onsetMS
	}
}

func unitFromSelection(selection *voicebank.Selection, position int, noteStart, duration float64, prediction prosody.Prediction, role string) Unit {
	entry := selection.Entry
	aliasKind := selection.Kind
	if aliasKind == "" {
		aliasKind = voicebank.ClassifyAlias(selection.Alias)
	}
	unit := Unit{
		Position:            position,
		Role:                role,
		Mora:                selection.Mora.Text,
		Alias:               selection.Alias,
		AliasKind:           string(aliasKind),
		FallbackTier:        selection.FallbackTier,
		SubbankID:           selection.SubbankID,
		Color:               selection.Color,
		RequestedTone:       selection.RequestedTone,
		ResolvedTone:        selection.ResolvedTone,
		EntryStatus:         selection.EntryStatus,
		EntryValidation:     append([]string(nil), selection.EntryValidation...),
		CandidateRejections: append([]voicebank.CandidateRejection(nil), selection.CandidateRejections...),
		Source:              entry.Filename,
		Silent:              entry.Filename == "",
		OtoPath:             entry.OtoPath,
		OtoLine:             entry.Line,
		NoteStartMS:         noteStart,
		DurationMS:          duration,
		OffsetMS:            entry.Offset,
		ConsonantMS:         entry.Fixed,
		CutoffMS:            entry.Blank,
		PreutteranceMS:      entry.Preutterance,
		OverlapMS:           entry.Overlap,
		PitchFactor:         prediction.PitchFactor,
		EnergyFactor:        prediction.EnergyFactor,
		CandidateCount:      selection.CandidateCount,
		TargetScore:         selection.TargetScore,
		JoinScore:           selection.JoinScore,
		PathScore:           selection.PathScore,
	}
	if selection.Mora.Language == linguistics.LanguageEnglish {
		fixed := entry.Fixed
		unit.SourceFixedMS = &fixed
	}
	if role == "transition" {
		unit.ParentPosition = position
		unit.TransitionFrom = transitionContext(selection.Alias)
		unit.TransitionTo = transitionTarget(selection.Alias)
		unit.PitchFactor = 1
		unit.EnergyFactor = 1
		unit.preserveTiming()
		unit.PreutteranceMS, unit.OverlapMS = transitionTiming(entry, duration)
		if unit.SourceFixedMS == nil {
			unit.ConsonantMS = math.Min(math.Max(0, entry.Fixed), duration)
		}
	} else if role == "ending" {
		unit.ParentPosition = position
	}
	return unit
}

func standaloneStopClosureMS(mora linguistics.Mora, unit *Unit) float64 {
	if mora.Language != linguistics.LanguageEnglish || mora.Vowel != "" || len(mora.Phones) != 1 || !englishStop(mora.Text) {
		return 0
	}
	if parts := strings.Fields(unit.Alias); len(parts) == 0 || !strings.HasPrefix(parts[0], mora.Text) {
		return 0
	}
	release := unit.ConsonantMS
	if unit.CutoffMS < 0 {
		release = -unit.CutoffMS
	}
	release = math.Min(90, release-unit.PreutteranceMS)
	return math.Max(0, math.Min(unit.DurationMS*.55, unit.DurationMS-release))
}

func englishStop(symbol string) bool {
	switch symbol {
	case "p", "b", "t", "d", "k", "g", "ch", "jh", "dx":
		return true
	}
	return false
}

func isEnglishCodaUnit(mora linguistics.Mora) bool {
	return mora.Language == linguistics.LanguageEnglish && mora.Vowel == "" && len(mora.Phones) == 1 && mora.Phones[0].Role == "coda"
}

func endingLayoutForSelection(mora linguistics.Mora, moraDuration float64, endings []voicebank.Selection, phraseFinal bool) (durations []float64, splitMain bool, appendTotal float64) {
	if len(endings) == 0 {
		return nil, false, 0
	}
	hasCoda := false
	for _, e := range endings {
		if len(e.CodaPhones) > 0 {
			hasCoda = true
			break
		}
	}
	durations = make([]float64, len(endings))
	if hasCoda {
		base := math.Max(45, math.Min(75, moraDuration*0.30))
		base = math.Min(base, moraDuration*0.58/float64(len(endings)))
		for i := range durations {
			durations[i] = base
		}
		if phraseFinal {
			last := len(endings) - 1
			releaseTail := 165.0
			if conSpan := endings[last].Entry.Fixed - endings[last].Entry.Preutterance; conSpan > 80 {
				releaseTail = math.Max(145.0, math.Min(195.0, conSpan))
			}
			durations[last] = releaseTail
			return durations, true, releaseTail
		}
		return durations, true, 0
	}
	if mora.Language == linguistics.LanguageEnglish && mora.Vowel == "" {
		if phraseFinal && len(endings) == 1 && isEnglishCodaUnit(mora) {
			durations[0] = moraDuration * .6
			return durations, true, 0
		}
		dur := 140.0
		for i := range durations {
			durations[i] = dur
		}
		return durations, false, dur * float64(len(endings))
	}
	d := endingDurationFor(moraDuration, len(endings))
	for i := range durations {
		durations[i] = d
	}
	return durations, false, 0
}

func endingDurationFor(moraDuration float64, count int) float64 {
	if count <= 0 {
		return 0
	}
	target := math.Max(12, math.Min(60, moraDuration/6))
	return math.Min(target, moraDuration*0.5/float64(count))
}

// 短いVCは次の子音を圧縮するため、子音長まで延ばす（モーラ長の3/4が上限）。
func cvvcTransitionDuration(vc, cv oto.Entry, moraDuration float64) float64 {
	duration := transitionDurationFor(vc, moraDuration)
	consonant := cv.Preutterance - math.Min(math.Max(0, cv.Overlap), math.Max(0, cv.Preutterance))
	return math.Max(duration, math.Min(consonant, moraDuration*0.75))
}

func transitionDurationFor(entry oto.Entry, moraDuration float64) float64 {
	base := entry.Preutterance - math.Min(math.Max(0, entry.Overlap), math.Max(0, entry.Preutterance))
	if base <= 0 {
		base = 35
	}
	maximum := math.Max(24, moraDuration*0.45)
	return math.Max(12, math.Min(maximum, base))
}

func transitionTiming(entry oto.Entry, duration float64) (preutterance, overlap float64) {
	preutterance = math.Max(0, entry.Preutterance)
	if preutterance <= 0 {
		preutterance = duration
	}
	overlap = math.Max(0, math.Min(entry.Overlap, preutterance))
	return preutterance, overlap
}

func transitionContext(alias string) string {
	parts := strings.Fields(alias)
	if len(parts) == 2 {
		return parts[0]
	}
	return ""
}

func transitionTarget(alias string) string {
	parts := strings.Fields(alias)
	if len(parts) == 2 {
		return parts[1]
	}
	return ""
}

// ValidateMoraDurationsは手動のモーラ長が、休止を含む全モーラ数と一致するか確かめる。
// 休止を飛ばした配列を渡すと、値が後ろへずれて別のモーラが伸びるため、黙って受け付けない。
// 日本語の波形合成は部分的な配列を許すので、参照照合でのみ使う。
func ValidateMoraDurations(morae []linguistics.Mora, durations []float64) error {
	if len(durations) == 0 {
		return nil
	}
	if len(durations) != len(morae) {
		return fmt.Errorf("mora_durations_ms must have %d entries including pauses, got %d", len(morae), len(durations))
	}
	return nil
}

// ConfiguredMoraDurationは手動指定のモーラ長を返す。
func ConfiguredMoraDuration(position int, durations []float64) (float64, bool) {
	if position < 0 || position >= len(durations) {
		return 0, false
	}
	duration := durations[position]
	if duration <= 0 {
		return 0, false
	}
	return duration, true
}

// DurationForは基準モーラ長へ言語別の長さ規則を適用する。
func PredictedDuration(base float64, prediction prosody.Prediction) float64 {
	if prediction.DurationMS > 0 {
		return prediction.DurationMS
	}
	if prediction.DurationFactor > 0 {
		return base * prediction.DurationFactor
	}
	return base
}

func DurationFor(mora linguistics.Mora, base float64) float64 {
	if mora.DurationScale > 0 {
		return base * mora.DurationScale
	}
	switch mora.Vowel {
	case "n":
		return base * 0.9
	}
	if mora.Text == "ー" {
		return base * 1.2
	}
	return base
}

const CVVCTimingSequential = "sequential"

func ValidateCVVC(timing string, gain float64) error {
	if timing != "" && timing != CVVCTimingSequential {
		return fmt.Errorf("unknown CVVC timing mode %q", timing)
	}
	if !(gain >= 0 && gain <= 1) {
		return fmt.Errorf("CVVC transition gain must be between 0 and 1; got %.3f", gain)
	}
	return nil
}
