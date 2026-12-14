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

	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/render/flags"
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

func (r *Renderer) Render(phrase *base.ClassicPhrase, cfg base.ClassicConfig) (*wav.PCM, error) {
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

	const tempo = 120
	tone := phrase.Tone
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

	for i := range phrase.Phones {
		phone := &phrase.Phones[i]
		if phone.Silent {
			continue
		}
		phoneTiming := phone.Placement
		effTiming := phone.Timing
		effectiveFlags := phone.EffectiveFlags
		if effectiveFlags == "" && (phrase.Flags != "" || phone.Flags != "") {
			effectiveFlags = flags.MergeUnit(resamplerDescs, phrase.Flags, phone.Flags)
		}

		envelopePoints := sanitizeClassicEnvelope(phone.Envelope)

		unitVelocity := autoVelocity(phone.Input.PreutteranceMS, phoneTiming.Preutter, phrase.Processing[i].HasOnset)
		stretchRatio := math.Exp2(1 - float64(unitVelocity)/100)
		offset, consonant, cutoff, pitchLeadingMS := resamplerTiming(phone.Input.OffsetMS, effTiming.ConsonantMS, phone.Input.CutoffMS, phone.Input.PreutteranceMS, phoneTiming.Preutter, stretchRatio)
		skipOverMS := pitchLeadingMS - phoneTiming.Preutter
		durationCorrection := phoneTiming.Preutter - phoneTiming.TailIntrude + phoneTiming.TailOverlap
		requiredMS := math.Max(phone.DurationMS+durationCorrection+skipOverMS, consonant)
		requiredMS = math.Ceil(requiredMS/50.0+0.5) * 50.0

		pitchLengthMS := envelopePoints[4].XMS + pitchLeadingMS
		pitchCount := max(1, int(math.Ceil(pitchLengthMS/pitchIntervalMS)))
		pitchValues := make([]int, pitchCount)
		pitchStartMS := phone.NoteStartMS - pitchLeadingMS
		for pIdx := range pitchValues {
			timeMS := pitchStartMS + float64(pIdx)*pitchIntervalMS
			pitchValues[pIdx] = int(math.Round(1200 * math.Log2(phrase.TargetAt(timeMS)/midi.Frequency(tone))))
		}

		jobs = append(jobs, resamplerJob{
			alias: phone.Alias,
			args: resamplerArgs{
				sourceID:    newSourceID(phrase.Voicebank, phrase.Processing[i].OtoPath, phone.Path),
				input:       phone.Path,
				tone:        tone,
				velocity:    unitVelocity,
				flags:       manifest.filterFlags(effectiveFlags, resamplerDescs),
				offsetMS:    offset,
				requiredMS:  requiredMS,
				consonantMS: consonant,
				cutoffMS:    cutoff,
				volume:      int(phone.Volume),
				modulation:  0,
				tempo:       tempo,
				pitches:     pitchValues,
			},
		})
		prepared = append(prepared, preparedUnit{
			unitIndex:          i,
			alias:              phone.Alias,
			positionMS:         phone.PositionMS,
			skipMS:             skipOverMS,
			durationMS:         phone.DurationMS,
			durationCorrection: durationCorrection,
			overlapMS:          phoneTiming.Overlap,
			envelope:           envelopePoints,
			targetF0Hz:         phrase.Processing[i].TargetF0Hz,
			pan:                float64(phone.Pan),
		})
		panned = panned || phone.Pan != 0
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
	minFrames := base.MsToFrames(phrase.OutputDurationMS, sampleRate)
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

func autoVelocity(preutterance, leading float64, hasOnset bool) int {
	if leading <= 0 || preutterance <= leading || !hasOnset {
		return 100
	}
	return min(200, 100+int(math.Floor(100*math.Log2(preutterance/leading))))
}
