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
	"strings"

	"github.com/yh2237/UtauTTS/internal/midi"
	"github.com/yh2237/UtauTTS/internal/pan"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/audiodsp/wav"
)

func (r *Renderer) Info() base.RendererInfo {
	info := base.RendererInfo{
		ID:          base.RendererClassic,
		DisplayName: "Classic",
		Available:   true,
		Deprecated:  true,
		UsesTools:   true,
	}
	if len(r.Tools().Resamplers) == 0 {
		info.Available = false
		info.Reason = "no resampler found in resamplers/"
	}
	return info
}

func (r *Renderer) Render(synthesisPlan *plan.Plan, cfg base.Config) (*wav.PCM, error) {
	return r.render(synthesisPlan, cfg)
}

func resamplerFlags(path string) ([]flags.Descriptor, string) {
	return discoverResamplerFlags(path)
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

const moreCompatibilityHint = "use moresampler as the wavtool too, or set resampler-compatibility on in moreconfig.txt"

func checkResamplerCompatibility(path, wavtoolKind string) error {
	name := filepath.Base(path)
	if wavtoolKind == "external" || !strings.EqualFold(strings.TrimSuffix(name, filepath.Ext(name)), "moresampler") {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "moreconfig.txt"))
	if err != nil {
		return nil
	}
	disabled := false
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "resampler-compatibility" {
			continue
		}
		if fields[1] != "off" {
			return nil
		}
		disabled = true
	}
	if disabled {
		return errors.New("resampler-compatibility is off and the built-in wavtool requires WAV input; " + moreCompatibilityHint)
	}
	return nil
}

func (r *Renderer) render(synthesisPlan *plan.Plan, cfg base.Config) (*wav.PCM, error) {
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

	resamplerTool, err := r.resampler(cfg)
	if err != nil {
		return nil, &base.ToolError{Kind: "resampler", Err: err}
	}
	resamplerPath := resamplerTool.Path
	resamplerDescs := resamplerTool.Flags
	manifest := loadOpenUtauManifest(resamplerPath)
	if manifest.ExpressionFilter {
		resamplerDescs = manifest.descriptors()
	}
	wavtoolKind, wavtoolPath, err := r.wavtool(cfg)
	if err != nil {
		return nil, &base.ToolError{Kind: "wavtool", Err: err}
	}
	if err := checkResamplerCompatibility(resamplerPath, wavtoolKind); err != nil {
		return nil, &base.ToolError{Kind: "resampler", ID: resamplerTool.ID, Err: err}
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
	if synthesisPlan.SingleCV && !cfg.Classic.VelocitySet {
		for i, unit := range phoneUnits {
			original := synthesisPlan.Units[i]
			if !hasCVOnset(synthesisPlan, original) || original.PreutteranceMS <= unit.PreutteranceMS {
				continue
			}
			ratio := unit.PreutteranceMS / original.PreutteranceMS
			phoneUnits[i].OverlapMS = math.Min(unit.OverlapMS, base.SingleCVOverlapMS(synthesisPlan, original, original.PreutteranceMS)*ratio)
		}
	}
	phoneTimings, phraseStartMS := base.OpenUtauPhoneTimingsWithCoda(phoneUnits, cfg.CVVCTiming, true)
	leadingMS := base.LimitLeadingPreutterance(math.Max(0, -phraseStartMS), cfg.LeadingPreutteranceMS)
	synthesisPlan.LeadingMarginMS = leadingMS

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

	reference, ok := voicebank.ToneFrequency(synthesisPlan.Tone)
	if !ok {
		reference, _ = voicebank.ToneFrequency(voicebank.DefaultTone)
	}
	tone := max(0, min(127, int(math.Round(69+12*math.Log2(reference/440.0)))))
	pitches := make([]float64, len(synthesisPlan.Units))
	for i := range pitches {
		pitches[i] = reference
	}
	factors := base.IdentityFactors(len(pitches))
	if cfg.ApplyPitch {
		factors = base.AnalyzeIntonationFromPitches(synthesisPlan, timings, pitches, cfg.IntonationStrength)
	}
	unitPitch := base.NewUnitPitch(synthesisPlan, cfg.ApplyPitch)
	targetAt := func(timeMS float64) float64 {
		return base.F0AtTime(synthesisPlan, pitches, factors, reference, timeMS) *
			unitPitch.FactorAt(timeMS) * base.PitchCurveFactorAt(cfg.PitchCurve, timeMS)
	}

	const frameMS = 10.0
	curveStartMS := -leadingMS
	frames := max(2, int(math.Ceil((synthesisPlan.DurationMS+cfg.ReleaseMS+leadingMS)/frameMS))+2)
	if cfg.PitchBase != nil {
		*cfg.PitchBase = base.PitchBaseTrack(synthesisPlan, pitches, factors, reference, curveStartMS, frameMS, frames)
	}
	if cfg.TargetF0 != nil {
		hz := make([]float64, frames)
		for f := 0; f < frames; f++ {
			hz[f] = targetAt(curveStartMS + float64(f)*frameMS)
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
		envelope           []base.EnvelopePoint
		targetF0Hz         float64
		pan                float64
	}

	var jobs []resamplerJob
	var prepared []preparedUnit
	panned := false
	pitchIntervalMS := utauPitchIntervalMS(tempo)

	for i := range synthesisPlan.Units {
		unit := &synthesisPlan.Units[i]
		if unit.Silent {
			continue
		}
		phoneTiming := phoneTimings[i]
		effTiming := timings[i]
		effectiveFlags := unit.EffectiveFlags
		if effectiveFlags == "" && (cfg.Flags != "" || unit.Flags != "") {
			effectiveFlags = flags.MergeUnit(resamplerDescs, cfg.Flags, unit.Flags)
		}

		envelopePoints := base.OpenUtauEnvelopeFromTiming(*unit, phoneTiming)
		if cfg.CVVCPreBoundaryFade && unit.Role == "transition" {
			envelopePoints = base.CVVCPreBoundaryEnvelope(envelopePoints, phoneTiming)
		}
		envelopePoints = sanitizeClassicEnvelope(envelopePoints)

		unitVelocity := velocity
		if !cfg.Classic.VelocitySet {
			unitVelocity = autoVelocity(synthesisPlan, *unit, phoneTiming.Preutter)
		}
		stretchRatio := math.Exp2(1 - float64(unitVelocity)/100)
		offset, consonant, cutoff, pitchLeadingMS := resamplerTiming(unit.OffsetMS, effTiming.ConsonantMS, unit.CutoffMS, unit.PreutteranceMS, phoneTiming.Preutter, stretchRatio)
		skipOverMS := pitchLeadingMS - phoneTiming.Preutter
		durationCorrection := phoneTiming.Preutter - phoneTiming.TailIntrude + phoneTiming.TailOverlap
		requiredMS := math.Max(unit.DurationMS+durationCorrection+skipOverMS, consonant)
		requiredMS = math.Ceil(requiredMS/50.0+0.5) * 50.0

		pitchLengthMS := envelopePoints[4].XMS + pitchLeadingMS
		pitchCount := max(1, int(math.Ceil(pitchLengthMS/pitchIntervalMS)))
		pitchValues := make([]int, pitchCount)
		pitchStartMS := unit.NoteStartMS - pitchLeadingMS
		for pIdx := range pitchValues {
			timeMS := pitchStartMS + float64(pIdx)*pitchIntervalMS
			pitchValues[pIdx] = int(math.Round(1200 * math.Log2(targetAt(timeMS)/midi.Frequency(tone))))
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
		unit.SourceF0Hz = 0
		targetF0 := targetAt(unit.NoteStartMS)
		unit.TargetF0Hz = targetF0
		unit.IntonationFactor = factors[i]

		jobs = append(jobs, resamplerJob{
			alias: unit.Alias,
			args: resamplerArgs{
				sourceID:    newSourceID(synthesisPlan.Voicebank, unit.OtoPath, unit.Source),
				input:       unit.Source,
				tone:        tone,
				velocity:    unitVelocity,
				flags:       manifest.filterFlags(effectiveFlags, resamplerDescs),
				offsetMS:    offset,
				requiredMS:  requiredMS,
				consonantMS: consonant,
				cutoffMS:    cutoff,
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
			skipMS:             skipOverMS,
			durationMS:         unit.DurationMS,
			durationCorrection: durationCorrection,
			overlapMS:          phoneTiming.Overlap,
			envelope:           envelopePoints,
			targetF0Hz:         targetF0,
			pan:                float64(unit.Pan),
		})
		panned = panned || unit.Pan != 0
	}
	if len(jobs) == 0 {
		return nil, errors.New("classic renderer has no voiced units to render")
	}

	outputPaths, release, err := runResamplerJobs(cfg.Context, resamplerPath, tempDir, jobs, manifest.Files)
	if err != nil {
		return nil, &base.ToolError{Kind: "resampler", ID: resamplerTool.ID, Err: err}
	}
	defer release()

	if wavtoolKind == "external" {
		extItems := make([]externalWavtoolItem, len(prepared))
		pans := make([]float64, len(prepared))
		for i, item := range prepared {
			pans[i] = item.pan
			extItems[i] = externalWavtoolItem{
				alias:              item.alias,
				inputWAV:           outputPaths[i],
				resampler:          resamplerPath,
				args:               jobs[i].args,
				positionMS:         item.positionMS,
				skipMS:             item.skipMS,
				durationMS:         item.durationMS,
				durationCorrection: item.durationCorrection,
				tempo:              tempo,
				envelope:           item.envelope,
				overlapMS:          item.overlapMS,
			}
		}
		var pcm *wav.PCM
		if panned {
			pcm, err = runExternalWavtoolStereo(cfg.Context, wavtoolPath, tempDir, extItems, pans)
		} else {
			pcm, err = runExternalWavtoolSequence(cfg.Context, wavtoolPath, filepath.Join(tempDir, "phrase.wav"), extItems)
		}
		if err != nil {
			return nil, &base.ToolError{Kind: "wavtool", ID: filepath.Base(wavtoolPath), Err: err}
		}
		return pcm, nil
	}

	segments := make([]mixSegment, 0, len(prepared))
	sampleRate := 0
	for i, item := range prepared {
		pcm, readErr := wav.ReadFile(outputPaths[i])
		if readErr != nil {
			if isMoresamplerPlaceholder(outputPaths[i]) {
				readErr = errors.New("moresampler wrote LLSM data instead of WAV; " + moreCompatibilityHint)
			}
			return nil, &base.ToolError{Kind: "resampler", ID: resamplerTool.ID, Err: fmt.Errorf("read resampled unit %q: %w", item.alias, readErr)}
		}
		pcm = base.ToMono(pcm)
		if sampleRate == 0 {
			sampleRate = pcm.SampleRate
		}
		if pcm.SampleRate != sampleRate {
			pcm = base.ResampleRate(pcm, sampleRate)
		}
		segment := mixSegment{
			positionMS: item.positionMS,
			skipMS:     item.skipMS,
			wave:       base.PCMFloats(pcm.Data),
			envelope:   item.envelope,
			f0Hz:       item.targetF0Hz,
		}
		if panned {
			left, right := pan.Gains(item.pan)
			segment.gains = []float64{left, right}
		}
		segments = append(segments, segment)
	}
	if sampleRate == 0 || len(segments) == 0 {
		return nil, errors.New("external resampler produced no samples")
	}

	channels := 1
	if panned {
		channels = 2
	}
	minFrames := base.MsToFrames(synthesisPlan.DurationMS+cfg.ReleaseMS+leadingMS, sampleRate)
	mixed := mixSegmentChannels(segments, sampleRate, minFrames, wavtoolKind == base.WavtoolConvergence, channels)
	return &wav.PCM{SampleRate: sampleRate, Channels: channels, Data: base.FloatPCM(mixed)}, nil
}

func resamplerTiming(offset, consonant, cutoff, preutter, leading, stretch float64) (float64, float64, float64, float64) {
	pulled := math.RoundToEven((leading/stretch-preutter)*1000) / 1000
	pulled = clampFloat(pulled, 0, math.Max(0, offset))
	if cutoff < 0 {
		cutoff -= pulled
	}
	return offset - pulled, consonant + pulled, cutoff, (preutter + pulled) * stretch
}

func hasCVOnset(p *plan.Plan, unit plan.Unit) bool {
	return p.SingleCV && !unit.Silent && unit.Role == "mora" && !base.IsVCVUnit(unit) && base.SingleCVOnset(p, unit) != ""
}

func autoVelocity(p *plan.Plan, unit plan.Unit, leading float64) int {
	if leading <= 0 || unit.PreutteranceMS <= leading || !hasCVOnset(p, unit) {
		return 100
	}
	return min(200, 100+int(math.Floor(100*math.Log2(unit.PreutteranceMS/leading))))
}
