//go:build !js

package classic

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/audiodsp/wav"
)

type Renderer struct{}

func (Renderer) ID() string { return base.RendererClassic }

func (Renderer) Info() base.RendererInfo {
	return base.RendererInfo{
		ID:          base.RendererClassic,
		DisplayName: "Classic",
		Available:   true,
		Deprecated:  true,
	}
}

func (Renderer) FlagDescriptors(cfg base.Config) []flags.Descriptor {
	tool, err := ResolveResamplerTool(cfg.Classic.Resampler, cfg.Classic.ResamplerPath, cfg.Classic.ToolDirectories, catalogFromOptions(cfg.Classic))
	if err != nil {
		return nil
	}
	if len(tool.Flags) > 0 {
		return tool.Flags
	}
	descs, _ := discoverResamplerFlags(tool.Path)
	return descs
}

func (Renderer) Render(synthesisPlan *plan.Plan, cfg base.Config) (*wav.PCM, error) {
	return renderClassic(synthesisPlan, cfg)
}

func isMoresamplerPlaceholder(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	head := make([]byte, 32)
	n, _ := io.ReadFull(file, head)
	return bytes.HasPrefix(head[:n], []byte("This is a dummy file"))
}

func renderClassic(synthesisPlan *plan.Plan, cfg base.Config) (*wav.PCM, error) {
	if synthesisPlan == nil || len(synthesisPlan.Units) == 0 {
		return nil, errors.New("empty synthesis plan")
	}
	if err := base.ContextError(cfg.Context); err != nil {
		return nil, err
	}
	if cfg.CVVCTiming == "" {
		cfg.CVVCTiming = base.CVVCTimingSequential
	}
	if cfg.CVVCTiming != base.CVVCTimingSequential {
		return nil, fmt.Errorf("unknown CVVC timing mode %q", cfg.CVVCTiming)
	}
	if cfg.CVVCTransitionGain == 0 {
		cfg.CVVCTransitionGain = 1
	}
	if cfg.CVVCTransitionGain < 0 || cfg.CVVCTransitionGain > 1 {
		return nil, fmt.Errorf("CVVC transition gain must be between 0 and 1; got %.3f", cfg.CVVCTransitionGain)
	}
	synthesisPlan.CVVCTiming = cfg.CVVCTiming
	synthesisPlan.CVVCTransitionGain = cfg.CVVCTransitionGain
	synthesisPlan.CVVCPreBoundaryFade = cfg.CVVCPreBoundaryFade

	cachedCatalog := catalogFromOptions(cfg.Classic)
	resamplerTool, err := ResolveResamplerTool(cfg.Classic.Resampler, cfg.Classic.ResamplerPath, cfg.Classic.ToolDirectories, cachedCatalog)
	if err != nil {
		return nil, err
	}
	resamplerPath := resamplerTool.Path
	resamplerDescs := resamplerTool.Flags
	if len(resamplerDescs) == 0 {
		resamplerDescs, _ = discoverResamplerFlags(resamplerPath)
	}
	wavtoolKind, wavtoolPath, err := ResolveWavtoolWithCatalog(cfg.Classic.Wavtool, cfg.Classic.WavtoolPath, cfg.Classic.ToolDirectories, cachedCatalog)
	if err != nil {
		return nil, err
	}

	velocity := 100
	if cfg.Classic.VelocitySet {
		velocity = cfg.Classic.Velocity
	}
	modulation := 0
	if cfg.Classic.ModulationSet {
		modulation = cfg.Classic.Modulation
	}
	tempo := cfg.Classic.Tempo
	if tempo <= 0 {
		tempo = 120
	}
	if velocity < 0 || velocity > 200 {
		return nil, fmt.Errorf("velocity must be between 0 and 200; got %d", velocity)
	}
	if modulation < 0 || modulation > 100 {
		return nil, fmt.Errorf("modulation must be between 0 and 100; got %d", modulation)
	}

	phoneUnits := base.NormalizedPhoneTimingUnits(synthesisPlan, cfg.ReleaseMS)
	phoneTimings, phraseStartMS := base.OpenUtauPhoneTimingsWithCoda(phoneUnits, cfg.CVVCTiming, true)
	leadingMS := base.LimitLeadingPreutterance(math.Max(0, -phraseStartMS), cfg.LeadingPreutteranceMS)
	synthesisPlan.LeadingMarginMS = leadingMS

	cache := base.NewSourceCache()
	timings := make([]base.EffectiveTiming, len(synthesisPlan.Units))
	for i := range synthesisPlan.Units {
		unit := &synthesisPlan.Units[i]
		timings[i] = base.NormalizePlanTiming(synthesisPlan, *unit, cfg.ReleaseMS)
		if !unit.Silent {
			timings[i].PreutteranceMS = phoneTimings[i].Preutter
			timings[i].OverlapMS = phoneTimings[i].Overlap
			if unit.Role != "mora" || !base.IsVCVUnit(*unit) {
				timings[i].ConsonantMS = unit.ConsonantMS
				timings[i].Scale = 1
			}
		}
		unit.TimingScale = timings[i].Scale
		unit.EffectivePreutteranceMS = timings[i].PreutteranceMS
		unit.EffectiveConsonantMS = timings[i].ConsonantMS
		unit.EffectiveOverlapMS = timings[i].OverlapMS
		unit.IntonationFactor = 1
	}

	sourcePitches, _, err := base.MeasureWorldPitches(synthesisPlan, &cache)
	if err != nil {
		return nil, err
	}
	intonation := base.IdentityFactors(len(synthesisPlan.Units))
	if cfg.ApplyPitch {
		intonation = base.AnalyzeIntonationFromPitches(synthesisPlan, timings, sourcePitches, cfg.IntonationStrength)
	}
	reference := base.MedianFloat(base.NonzeroFloats(sourcePitches))
	if reference <= 0 {
		reference = 220
	}
	factors := make([]float64, len(synthesisPlan.Units))
	for i, unit := range synthesisPlan.Units {
		factors[i] = intonation[i] * base.EffectiveUnitPitchFactor(unit, cfg.ApplyPitch)
	}
	base.ApplyTonePitch(synthesisPlan, factors, reference)

	if cfg.TargetF0 != nil {
		const frameMS = 10.0
		curveStartMS := -leadingMS
		curveDurationMS := synthesisPlan.DurationMS + cfg.ReleaseMS + leadingMS
		frames := max(2, int(math.Ceil(curveDurationMS/frameMS))+2)
		hz := make([]float64, frames)
		for f := 0; f < frames; f++ {
			t := curveStartMS + float64(f)*frameMS
			hz[f] = base.F0AtTime(synthesisPlan, sourcePitches, factors, reference, t) * base.PitchCurveFactorAt(cfg.PitchCurve, t)
		}
		*cfg.TargetF0 = base.F0Track{StartMS: curveStartMS, FrameMS: frameMS, Hz: hz}
	}

	tempDir, err := os.MkdirTemp("", "utautts-classic-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)

	type preparedUnit struct {
		unitIndex          int
		alias              string
		positionMS         float64
		skipMS             float64
		durationMS         float64
		durationCorrection float64
		overlapMS          float64
		noteStartMS        float64
		envelope           []base.EnvelopePoint
		targetF0Hz         float64
	}

	var jobs []resamplerJob
	var prepared []preparedUnit
	pitchIntervalMS := utauPitchIntervalMS(tempo)
	stretchRatio := math.Pow(2, 1-float64(velocity)*0.01)

	for i := range synthesisPlan.Units {
		unit := &synthesisPlan.Units[i]
		if unit.Silent {
			continue
		}
		phoneTiming := phoneTimings[i]
		effTiming := timings[i]
		effectiveFlags := unit.EffectiveFlags
		if effectiveFlags == "" && (cfg.Flags != "" || unit.Flags != "") {
			effectiveFlags = flags.MergeWithDescriptors(resamplerDescs, cfg.Flags, unit.Flags)
		}

		envelopePoints := base.OpenUtauEnvelopeFromTiming(*unit, phoneTiming)
		if cfg.CVVCPreBoundaryFade && unit.Role == "transition" {
			envelopePoints = base.CVVCPreBoundaryEnvelope(envelopePoints, phoneTiming)
		}
		envelopePoints = sanitizeClassicEnvelope(envelopePoints)

		pitchLeadingMS := unit.PreutteranceMS * stretchRatio
		if base.IsVCVUnit(*unit) {
			pitchLeadingMS = effTiming.PreutteranceMS * stretchRatio
		}
		skipOverMS := pitchLeadingMS - phoneTiming.Preutter
		skipMS := math.Max(0, skipOverMS)
		durationCorrection := phoneTiming.Preutter - phoneTiming.TailIntrude + phoneTiming.TailOverlap
		requiredMS := math.Max(unit.DurationMS+durationCorrection+skipOverMS, effTiming.ConsonantMS)
		requiredMS = math.Ceil(requiredMS/50.0+0.5) * 50.0

		unitPitch := sourcePitches[i]
		if unitPitch <= 0 {
			unitPitch = reference
		}
		tone := max(0, min(127, int(math.Round(69+12*math.Log2(unitPitch/440.0)))))
		pitchLengthMS := envelopePoints[4].XMS + pitchLeadingMS
		pitchCount := max(1, int(math.Ceil(pitchLengthMS/pitchIntervalMS)))
		pitchValues := make([]int, pitchCount)
		pitchStartMS := unit.NoteStartMS - pitchLeadingMS
		for pIdx := range pitchValues {
			timeMS := pitchStartMS + float64(pIdx)*pitchIntervalMS
			target := base.F0AtTime(synthesisPlan, sourcePitches, factors, reference, timeMS)
			target *= base.PitchCurveFactorAt(cfg.PitchCurve, timeMS)
			pitchValues[pIdx] = int(math.Round(1200 * math.Log2(target/midiFrequency(tone))))
		}

		volume := 100
		if unit.EnergyFactor > 0 {
			volume = int(math.Round(clampFloat(unit.EnergyFactor*100.0, 1, 200)))
		}
		if unit.ResamplerVolumeOverride {
			volume = unit.ResamplerVolume
		}
		if unit.Role == "transition" {
			volume = int(math.Round(float64(volume) * cfg.CVVCTransitionGain))
		}
		unit.ResamplerVolume = volume
		unit.SourceF0Hz = sourcePitches[i]
		targetF0 := base.F0AtTime(synthesisPlan, sourcePitches, factors, reference, unit.NoteStartMS) *
			base.PitchCurveFactorAt(cfg.PitchCurve, unit.NoteStartMS)
		unit.TargetF0Hz = targetF0
		unit.IntonationFactor = intonation[i]

		outputPath := filepath.Join(tempDir, fmt.Sprintf("unit-%04d.wav", i))
		jobs = append(jobs, resamplerJob{
			alias: unit.Alias,
			args: resamplerArgs{
				input:       unit.Source,
				output:      outputPath,
				tone:        tone,
				velocity:    velocity,
				flags:       effectiveFlags,
				offsetMS:    unit.OffsetMS,
				requiredMS:  requiredMS,
				consonantMS: effTiming.ConsonantMS,
				cutoffMS:    unit.CutoffMS,
				volume:      volume,
				modulation:  modulation,
				tempo:       tempo,
				pitches:     pitchValues,
			},
		})
		prepared = append(prepared, preparedUnit{
			unitIndex:          i,
			alias:              unit.Alias,
			positionMS:         unit.NoteStartMS - phoneTiming.Preutter + leadingMS,
			skipMS:             skipMS,
			durationMS:         unit.DurationMS,
			durationCorrection: durationCorrection,
			overlapMS:          phoneTiming.Overlap,
			noteStartMS:        unit.NoteStartMS,
			envelope:           envelopePoints,
			targetF0Hz:         targetF0,
		})
	}
	if len(jobs) == 0 {
		return nil, errors.New("classic renderer has no voiced units to render")
	}

	outputPaths, err := runResamplerJobs(cfg.Context, resamplerPath, jobs)
	if err != nil {
		return nil, err
	}

	if wavtoolKind == "external" {
		extItems := make([]externalWavtoolItem, len(prepared))
		for i, item := range prepared {
			extItems[i] = externalWavtoolItem{
				alias:              item.alias,
				inputWAV:           outputPaths[i],
				positionMS:         item.positionMS,
				skipMS:             item.skipMS,
				durationMS:         item.durationMS,
				durationCorrection: item.durationCorrection,
				tempo:              tempo,
				envelope:           item.envelope,
				overlapMS:          item.overlapMS,
				noteStartMS:        item.noteStartMS,
			}
		}
		return runExternalWavtoolSequence(cfg.Context, wavtoolPath, filepath.Join(tempDir, "phrase.wav"), extItems)
	}

	segments := make([]mixSegment, 0, len(prepared))
	sampleRate := 0
	for i, item := range prepared {
		pcm, readErr := wav.ReadFile(outputPaths[i])
		if readErr != nil {
			if isMoresamplerPlaceholder(outputPaths[i]) {
				return nil, fmt.Errorf("read resampled unit %q: moresampler wrote LLSM data instead of WAV; use moresampler as the wavtool too, or set resampler-compatibility on in moreconfig.txt", item.alias)
			}
			return nil, fmt.Errorf("read resampled unit %q: %w", item.alias, readErr)
		}
		pcm = base.ToMono(pcm)
		if sampleRate == 0 {
			sampleRate = pcm.SampleRate
		}
		if pcm.SampleRate != sampleRate {
			pcm = base.ResampleRate(pcm, sampleRate)
		}
		segments = append(segments, mixSegment{
			positionMS: item.positionMS,
			skipMS:     item.skipMS,
			wave:       base.PCMFloats(pcm.Data),
			envelope:   item.envelope,
			f0Hz:       item.targetF0Hz,
		})
	}
	if sampleRate == 0 || len(segments) == 0 {
		return nil, errors.New("external resampler produced no samples")
	}

	minFrames := base.MsToFrames(synthesisPlan.DurationMS+cfg.ReleaseMS+leadingMS, sampleRate)
	mixed := mixSegments(segments, sampleRate, minFrames, wavtoolKind == base.WavtoolConvergence)
	return &wav.PCM{SampleRate: sampleRate, Channels: 1, Data: base.FloatPCM(mixed)}, nil
}
