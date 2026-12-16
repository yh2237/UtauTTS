package base

import (
	"fmt"
	"math"
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/speechtimeline"
	"github.com/yh2237/UtauTTS/internal/speechtiming"
	"github.com/yh2237/UtauTTS/internal/worldrender"
	"github.com/yh2237/audiodsp/wav"
)

type WorldOutput struct {
	Audio  *wav.PCM
	Speech []worldrender.SpeechResult
}

type WorldPhrase struct {
	*RenderPhrase
	Processing []WorldPhone
	LegacyMix  bool
	TimingWarp *worldrender.TimingWarp
	F0         F0Track
	SampleRate int
	Cache      *SourceCache
}

type WorldPhone struct {
	GapRepair, Legato                                 bool
	SkipMS, FadeOutMS, RequiredLengthMS, EnergyFactor float64
	Speech                                            *worldrender.SpeechTiming
}

type worldPlanner struct {
	plan      *plan.Plan
	timing    *WorldPhrase
	cfg       Config
	legacyMix bool
}

func (b worldPlanner) prepare() {
	synthesisPlan, cfg := b.plan, b.cfg
	b.legacyMix = legacyJapaneseContinuousMix(synthesisPlan)
	b.timing.LegacyMix = b.legacyMix
	b.timing.TimingWarp = timingWarpJob(synthesisPlan, cfg, len(b.timing.F0.Hz))
	for i := range synthesisPlan.Units {
		unit := &synthesisPlan.Units[i]
		unit.SpeechRetimeApplied = false
		unit.SpeechJoinApplied = false
		unit.SpeechTransitionApplied = false
		unit.StopBurstApplied = false
		unit.StopBurstGain = 0
		unit.StopBurstReason = "not-required"
		unit.WorldRenderMode = plan.WorldRenderModeAdaptive
		unit.WorldRenderReason = "adaptive-default"
		unit.WorldGapRepairEligible = false
		unit.WorldGapRepairReason = "not-required"

		if unit.Silent {
			continue
		}
		phone := &b.timing.Phones[i]
		proc := &b.timing.Processing[i]
		proc.EnergyFactor = unit.EnergyFactor
		singleCVUnit := synthesisPlan.SingleCV && unit.Role == "mora"
		vcvUnit := unit.Role == "mora" && IsVCVUnit(*unit)
		proc.prepareWorldRange(phone, singleCVUnit)
		proc.FadeOutMS = phone.Envelope[4].XMS - phone.Envelope[3].XMS
		codaRelease := worldCodaReleaseEligible(synthesisPlan, *unit)
		if codaRelease {
			phone.Envelope, proc.FadeOutMS = codaReleaseEnvelope(*unit, phone.Envelope, proc.FadeOutMS)
			if closure, release, ok := worldCodaReleaseSplit(synthesisPlan, *unit, cfg.World); ok {
				unit.CodaClosureMS = closure
				unit.CodaReleaseMS = release
				unit.CodaReleaseSeparated = true
			}
		}
		strategy := b.resolveWorldSpeechStrategy(i, codaRelease, singleCVUnit, vcvUnit)
		proc.Speech = b.speechTiming(i, phone, strategy)
		gapRepair := b.legacyMix && worldGapRepairEligible(synthesisPlan, i)
		if b.legacyMix {
			unit.WorldRenderMode = plan.WorldRenderModeV13Compatible
			unit.WorldRenderReason = "japanese-continuous-low-processing"
		}
		proc.GapRepair = gapRepair
		unit.WorldGapRepairEligible = gapRepair
		if gapRepair {
			unit.WorldGapRepairReason = "same-vowel-voiced-boundary"
		}
	}
}

func (proc *WorldPhone) prepareWorldRange(phone *RenderPhone, singleCV bool) {
	t := phone.Placement
	fixed := phone.Input.FixedMS
	if singleCV {
		fixed = phone.Timing.ConsonantMS
	} else {
		proc.SkipMS = math.Max(0, phone.Input.PreutteranceMS-t.Preutter)
	}
	correction := t.Preutter - t.TailIntrude + t.TailOverlap
	length := math.Max(phone.DurationMS+correction, phone.Envelope[4].XMS+t.Preutter)
	proc.RequiredLengthMS = math.Max(length+proc.SkipMS, fixed)
	if phone.PositionMS < 0 {
		proc.SkipMS -= phone.PositionMS
		phone.PositionMS = 0
	}
}

type worldSpeechStrategy struct {
	codaRelease      bool
	singleCV         bool
	stopProtected    bool
	preserveStopOnly bool
	legacyE2BStop    bool
	stretch          bool
}

func (b worldPlanner) resolveWorldSpeechStrategy(i int, codaRelease, singleCVUnit, vcvUnit bool) worldSpeechStrategy {
	synthesisPlan, options := b.plan, b.cfg.World
	unit := &synthesisPlan.Units[i]
	strategy := worldSpeechStrategy{
		codaRelease:   codaRelease,
		singleCV:      singleCVUnit,
		stopProtected: worldStopProtection(synthesisPlan, *unit, options),
	}
	if SpeechStop(synthesisPlan, *unit) {
		if strategy.stopProtected {
			unit.StopBurstReason = "transient-detected"
		} else {
			unit.StopBurstReason = "transient-unreliable"
		}
	}
	strategy.preserveStopOnly = !b.legacyMix && unit.Role == "mora" && !singleCVUnit &&
		(!vcvUnit || e2bStopGeneralization(synthesisPlan, *unit, options)) && strategy.stopProtected
	strategy.legacyE2BStop = e2bLegacyStopPreserve(synthesisPlan, *unit, b.legacyMix, options) && !singleCVUnit
	// 固定部の補正をbridgeにも渡し、母音の伸びを抑える。
	strategy.stretch = unit.Role == "mora" && unit.StretchAdapted && !codaRelease
	return strategy
}

func (b worldPlanner) speechTiming(i int, phone *RenderPhone, strategy worldSpeechStrategy) *worldrender.SpeechTiming {
	synthesisPlan := b.plan
	unit := &synthesisPlan.Units[i]
	leadingMS := b.timing.LeadingMS
	proc := &b.timing.Processing[i]
	timing := phone.Timing
	var speech *worldrender.SpeechTiming
	if unit.Role == "mora" && (strategy.singleCV || strategy.preserveStopOnly || strategy.legacyE2BStop || strategy.stretch) {
		targetOnset := proc.SkipMS + phone.NoteStartMS + leadingMS - phone.PositionMS
		if strategy.singleCV {
			targetOnset = timing.PreutteranceMS
		}
		speech = &worldrender.SpeechTiming{UnitIndex: i, SourceOnsetMS: unit.SpeechProfile.OnsetMS(phone.Input.PreutteranceMS),
			TargetOnsetMS: targetOnset, ProtectStop: strategy.stopProtected, PreserveStopOnly: strategy.preserveStopOnly || strategy.legacyE2BStop}
		if unit.SpeechProfile != nil && unit.SpeechProfile.TransientConfidence >= stopTransientFloor {
			speech.SourceTransientMS = unit.SpeechProfile.TransientMS
			speech.SourceTransientDurationMS = unit.SpeechProfile.TransientDurationMS
		}
		if strategy.singleCV || strategy.stretch {
			speech.TargetFixedMS = timing.ConsonantMS
		}
		if i > 0 {
			if strategy.singleCV && SingleCVMoraBoundaryEligible(synthesisPlan, i) {
				speech.VowelJoin = !SingleCVProtectedOnset(synthesisPlan, *unit)
				speech.TargetJoinMS = timing.PreutteranceMS
				speech.TransitionLeftPhone = synthesisPlan.Morae[i-1].Vowel
				speech.TransitionRightPhone = SingleCVOnset(synthesisPlan, *unit)
				if speech.TransitionRightPhone == "" {
					speech.TransitionRightPhone = synthesisPlan.Morae[i].Vowel
				}
			} else {
				speech.VowelJoin = !synthesisPlan.Units[i-1].Silent && SpeechVowelJoin(synthesisPlan,
					RenderedUnit{Index: i - 1, Unit: synthesisPlan.Units[i-1]}, RenderedUnit{Index: i, Unit: *unit})
			}
		}
	}
	if strategy.codaRelease {
		speech = &worldrender.SpeechTiming{UnitIndex: i, SourceOnsetMS: unit.PreutteranceMS, TargetOnsetMS: proc.SkipMS + phone.NoteStartMS + leadingMS - phone.PositionMS, CodaRelease: true, ProtectStop: strategy.stopProtected}
		if unit.CodaReleaseSeparated {
			speech.SeparateRelease = true
			speech.ReleaseMS = unit.CodaReleaseMS
		}
		if unit.SpeechProfile != nil && unit.SpeechProfile.ReleaseTransientConfidence >= stopReleaseTransientFloor {
			speech.SourceTransientMS = unit.SpeechProfile.ReleaseTransientMS
			speech.SourceTransientDurationMS = unit.SpeechProfile.ReleaseTransientDurationMS
		}
	}
	return speech
}

func legacyJapaneseContinuousMix(synthesisPlan *plan.Plan) bool {
	if synthesisPlan == nil || synthesisPlan.SingleCV {
		return false
	}
	return linguistics.JapanesePlan(synthesisPlan.Language, synthesisPlan.Phonemizer)
}

func worldGapRepairEligible(synthesisPlan *plan.Plan, unitIndex int) bool {
	if synthesisPlan == nil || unitIndex <= 0 || unitIndex >= len(synthesisPlan.Units) {
		return false
	}
	previous, current := synthesisPlan.Units[unitIndex-1], synthesisPlan.Units[unitIndex]
	if previous.Silent || current.Silent || previous.Role != "mora" || current.Role != "mora" ||
		previous.Position+1 != current.Position || previous.Position < 0 || current.Position >= len(synthesisPlan.Morae) {
		return false
	}
	previousMora, currentMora := synthesisPlan.Morae[previous.Position], synthesisPlan.Morae[current.Position]
	return !previousMora.Pause && !currentMora.Pause && currentMora.Consonant == "" &&
		previousMora.Vowel != "" && previousMora.Vowel == currentMora.Vowel
}

func worldStopProtection(synthesisPlan *plan.Plan, unit plan.Unit, options WorldOptions) bool {
	if synthesisPlan == nil {
		return false
	}
	if !SpeechStop(synthesisPlan, unit) {
		return false
	}
	if unit.SpeechProfile == nil {
		return false
	}
	if unit.Role == "ending" || len(unit.CodaPhones) > 0 {
		return CodaReleaseStop(unit) && unit.SpeechProfile.ReleaseTransientMS > 0 &&
			unit.SpeechProfile.ReleaseTransientConfidence >= stopReleaseTransientFloor
	}
	if unit.SpeechProfile.TransientConfidence < stopTransientFloor || unit.SpeechProfile.TransientMS <= 0 {
		return false
	}
	language := strings.ToLower(strings.TrimSpace(synthesisPlan.Language))
	phonemizer := strings.ToLower(strings.TrimSpace(synthesisPlan.Phonemizer))
	japanese := linguistics.JapanesePlan(language, phonemizer)
	if japanese && strings.EqualFold(strings.TrimSpace(unit.AliasKind), "VCV") {
		return unit.SpeechProfile.TransientConfidence >= stopTransientVCVFloor
	}
	if japanese {
		return unit.SpeechProfile.TransientConfidence >= stopTransientJapaneseFloor
	}
	return true
}

func e2bStopGeneralization(synthesisPlan *plan.Plan, unit plan.Unit, options WorldOptions) bool {
	if synthesisPlan == nil || unit.Silent || unit.Role != "mora" {
		return false
	}
	return linguistics.JapanesePlan(synthesisPlan.Language, synthesisPlan.Phonemizer)
}

func e2bLegacyStopPreserve(synthesisPlan *plan.Plan, unit plan.Unit, legacyMix bool, options WorldOptions) bool {
	if !legacyMix || !e2bStopGeneralization(synthesisPlan, unit, options) {
		return false
	}
	return worldStopProtection(synthesisPlan, unit, options)
}

// VCVはoto.iniの境界を使い、壊れた境界だけを補正する。
// CVVCの子音長にはVCを含める。タイムラインは本体で計算する。
func timingWarpJob(synthesisPlan *plan.Plan, cfg Config, frames int) *worldrender.TimingWarp {
	if synthesisPlan == nil || !cfg.World.TimingWarp {
		return nil
	}
	japanese := isJapanesePlan(synthesisPlan)
	transition := map[int]float64{}
	for _, unit := range synthesisPlan.Units {
		if unit.Role == "transition" && !unit.Silent {
			transition[unit.Position] = unit.DurationMS
		}
	}
	margin := synthesisPlan.LeadingMarginMS
	var morae []speechtiming.Mora
	for _, unit := range synthesisPlan.Units {
		if unit.Role != "mora" || unit.Mora == "" {
			continue
		}
		// 録音のない促音も閉鎖としてモデルへ渡す。それ以外の無音は空白のsilになる。
		if unit.Silent && !(japanese && japaneseClosureMora(synthesisPlan, unit)) {
			continue
		}
		entry := speechtiming.Mora{
			Text: unit.Mora, NoteStartMS: unit.NoteStartMS, DurationMS: unit.DurationMS,
			EffectivePreutteranceMS: math.Max(unit.EffectivePreutteranceMS, transition[unit.Position]),
		}
		// 日本語以外はかな解析できないため、プランの音素区間を余白込みで渡す。
		if !japanese {
			for _, timing := range synthesisPlan.PhoneTimings {
				if timing.Position != unit.Position {
					continue
				}
				entry.Spans = append(entry.Spans, speechtiming.Span{
					Label: timing.Symbol,
					Start: (margin + timing.StartMS) / 1000,
					End:   (margin + timing.StartMS + timing.DurationMS) / 1000,
				})
			}
		}
		morae = append(morae, entry)
	}
	var timeline speechtiming.Timeline
	if japanese {
		timeline = speechtimeline.PhoneTimelineWithSilentGaps(morae, margin, frames)
	} else {
		timeline = speechtimeline.PhoneTimeline(morae, margin, frames)
	}
	spans := make([]worldrender.TimingWarpSpan, 0, len(timeline.Spans))
	for _, span := range timeline.Spans {
		spans = append(spans, worldrender.TimingWarpSpan{Label: span.Label, Start: span.Start, End: span.End})
	}
	return &worldrender.TimingWarp{Strength: 1, Language: synthesisPlan.Language, Spans: spans, Starts: timeline.Starts, Ends: timeline.Ends}
}

func isJapanesePlan(synthesisPlan *plan.Plan) bool {
	return linguistics.NormalizeLanguage(synthesisPlan.Language) == "ja"
}

func japaneseClosureMora(synthesisPlan *plan.Plan, unit plan.Unit) bool {
	if unit.Mora == "っ" || unit.Mora == "ッ" {
		return true
	}
	if synthesisPlan == nil || unit.Position < 0 || unit.Position >= len(synthesisPlan.Morae) {
		return false
	}
	mora := synthesisPlan.Morae[unit.Position]
	return !mora.Pause && mora.Vowel == "cl"
}

func applySpeechResults(synthesisPlan *plan.Plan, speechResults []worldrender.SpeechResult) error {
	for _, result := range speechResults {
		if result.UnitIndex < 0 || result.UnitIndex >= len(synthesisPlan.Units) {
			return fmt.Errorf("invalid WORLD speech report unit %d", result.UnitIndex)
		}
		unit := &synthesisPlan.Units[result.UnitIndex]
		unit.SpeechRetimeApplied = result.RetimeApplied
		unit.SpeechJoinApplied = result.JoinApplied
		unit.SpeechTransitionApplied = result.TransitionApplied
		unit.StopBurstApplied = result.StopBurstApplied
		unit.StopBurstGain = result.StopBurstGain
		if result.StopBurstApplied {
			unit.StopBurstReason = "transient-preserved"
		} else if unit.StopBurstReason == "transient-detected" {
			unit.StopBurstReason = "transient-outside-output"
		}
		if result.RetimeApplied {
			unit.EffectiveConsonantMS = result.TargetFixedMS
		}
	}
	return nil
}
