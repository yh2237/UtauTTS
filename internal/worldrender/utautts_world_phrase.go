package worldrender

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/yh2237/UtauTTS/internal/pan"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

type cachedWorldUnit struct {
	features   worldFeatures
	duration   float64
	gain       float64
	sampleRate int
}

type preparedWorldUnit struct {
	cached cachedWorldUnit
}

type worldMixUnit struct {
	speech  worldSpeechMap
	retimed bool
	gain    float64
	left2   float64
	right2  float64
}

type worldAnalysisJob struct {
	key     string
	item    Unit
	indexes []int
}

type worldAnalysisResult struct {
	entry cachedWorldUnit
	err   error
}

// worldPhraseStageはbridge内の処理段。名前はプロファイルに使う。
type worldPhraseStage struct {
	name string
	run  func(*worldPhrasePipeline) error
}

// worldPhrasePipelineはWORLDフレーズ合成の段階処理。各段はこの構造体だけを読み書きする。
type worldPhrasePipeline struct {
	ctx        context.Context
	engine     worldEngine
	cache      *worldFeatureCache
	input      phraseInput
	prepared   []preparedWorldUnit
	features   worldFeatures
	wave       []float64
	report     map[int]SpeechResult
	stopBursts map[int]float64
	fftSize    int
	timings    map[string]float64
}

var (
	worldFeatureStages = []worldPhraseStage{
		{"analysis", (*worldPhrasePipeline).analyze},
		{"mix", (*worldPhrasePipeline).mix},
		{"joins", (*worldPhrasePipeline).join},
		{"warp", (*worldPhrasePipeline).warp},
	}
	worldAudioStages = []worldPhraseStage{
		{"envelope", (*worldPhrasePipeline).envelope},
		{"flags", (*worldPhrasePipeline).flags},
		{"synthesis", (*worldPhrasePipeline).synthesize},
		{"bursts", (*worldPhrasePipeline).bursts},
	}
)

func runWorldPhrase(ctx context.Context, engine worldEngine, input phraseInput, cache *worldFeatureCache, stages ...[]worldPhraseStage) (*worldPhrasePipeline, error) {
	if len(input.F0Curve) < 2 {
		return nil, fmt.Errorf("WORLD phrase has no frames")
	}
	pipeline := &worldPhrasePipeline{ctx: ctx, engine: engine, cache: cache, input: input, report: map[int]SpeechResult{}, timings: map[string]float64{}}
	for _, stage := range slices.Concat(stages...) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		started := time.Now()
		if err := stage.run(pipeline); err != nil {
			return nil, fmt.Errorf("WORLD %s: %w", stage.name, err)
		}
		pipeline.timings[stage.name] = float64(time.Since(started).Microseconds()) / 1000
	}
	return pipeline, nil
}

func renderUtauTTSWorldPhrase(ctx context.Context, engine worldEngine, input phraseInput, cache *worldFeatureCache) (worldAudio, []SpeechResult, error) {
	started := time.Now()
	pipeline, err := runWorldPhrase(ctx, engine, input, cache, worldFeatureStages, worldAudioStages)
	if err != nil {
		return worldAudio{}, nil, err
	}
	results := pipeline.publish()
	if err := writeWorldProfile(input, pipeline.timings, time.Since(started)); err != nil {
		return worldAudio{}, nil, err
	}
	return pipeline.output(), results, nil
}

func measureWorldEnvelope(ctx context.Context, engine worldEngine, input phraseInput) (spectralenvelope.Track, error) {
	pipeline, err := runWorldPhrase(ctx, spectrumEngine{engine}, input, nil, worldFeatureStages)
	if err != nil {
		return spectralenvelope.Track{}, err
	}
	return envelopeTrack(input.levels, input.SampleRate, &pipeline.features), nil
}

func (p *worldPhrasePipeline) analyze() error {
	prepared, err := prepareWorldUnits(p.ctx, p.engine, p.input, p.cache, worldCPUWorkers(len(p.input.Units)))
	if err != nil {
		return err
	}
	p.prepared = prepared
	for _, item := range prepared {
		if p.fftSize == 0 {
			p.fftSize = item.cached.features.FFTSize
		}
		if item.cached.features.FFTSize != p.fftSize {
			return fmt.Errorf("WORLD units have inconsistent FFT sizes")
		}
	}
	for index, item := range p.input.Units {
		if item.Speech != nil && len(item.Speech.Anchors) > 0 {
			if _, ok := worldSpeechAnchors(item, p.prepared[index].cached.duration); !ok {
				return fmt.Errorf("invalid multilingual anchors for unit %d", index)
			}
		}
	}
	return nil
}

func (p *worldPhrasePipeline) mix() error {
	p.features = mixWorldFeatures(p.input, p.prepared, p.fftSize, worldCPUWorkers(len(p.input.F0Curve)))
	repairWorldFeatureGaps(p.input, p.prepared, &p.features)
	return nil
}

func (p *worldPhrasePipeline) join() error {
	p.report = applyWorldSpeechJoins(p.input, &p.features)
	for index, item := range p.input.Units {
		if item.Speech == nil {
			continue
		}
		anchors, ok := worldSpeechAnchors(item, p.prepared[index].cached.duration)
		entry := p.report[item.Speech.UnitIndex]
		entry.UnitIndex = item.Speech.UnitIndex
		entry.RetimeApplied, entry.TargetFixedMS = ok, anchors.targetFixed
		p.report[item.Speech.UnitIndex] = entry
	}
	return nil
}

func (p *worldPhrasePipeline) warp() error {
	return applyTimingWarp(p.input.timingWarp, p.input.SampleRate, &p.features)
}

func (p *worldPhrasePipeline) envelope() error {
	applyEnvelopeTarget(p.input.envelope, p.input.levels, p.input.SampleRate, &p.features)
	return nil
}

func (p *worldPhrasePipeline) flags() error {
	applyWorldFlags(p.input.Flags, p.input.SampleRate, &p.features)
	return nil
}

func (p *worldPhrasePipeline) synthesize() error {
	if err := validateWorldSynthesis(p.features, p.input.SampleRate); err != nil {
		return err
	}
	wave, err := p.engine.Synthesize(p.features, p.input.SampleRate)
	if err != nil {
		return err
	}
	p.wave = wave
	return nil
}

func (p *worldPhrasePipeline) bursts() error {
	p.stopBursts = mixProtectedStopBursts(p.input, p.prepared, p.wave, p.input.SampleRate)
	levelPhones(p.wave, p.input.SampleRate, p.input.levels)
	applyWorldPostWaveFlags(p.input.Flags, p.input.SampleRate, p.wave)
	return nil
}

func (p *worldPhrasePipeline) publish() []SpeechResult {
	var results []SpeechResult
	for _, item := range p.input.Units {
		if item.Speech == nil {
			continue
		}
		entry := p.report[item.Speech.UnitIndex]
		if gain := p.stopBursts[item.Speech.UnitIndex]; gain > 0 {
			entry.StopBurstApplied = true
			entry.StopBurstGain = gain
		}
		results = append(results, entry)
	}
	return results
}

// worldAudioは句の波形。channelsが2なら左右を交互に並べる。
type worldAudio struct {
	samples  []float32
	channels int
}

func (p *worldPhrasePipeline) output() worldAudio {
	if p.features.LeftGain == nil {
		output := make([]float32, len(p.wave))
		for index, sample := range p.wave {
			output[index] = float32(sample)
		}
		return worldAudio{samples: output, channels: 1}
	}
	left, right := smoothWorldPan(p.features.LeftGain), smoothWorldPan(p.features.RightGain)
	samplesPerFrame := float64(p.input.SampleRate) * p.features.periodMS() / 1000
	output := make([]float32, 2*len(p.wave))
	for index, sample := range p.wave {
		position := float64(index) / samplesPerFrame
		frame := min(int(position), len(left)-1)
		next := min(frame+1, len(left)-1)
		w := min(position-float64(frame), 1)
		output[2*index] = float32(sample * (left[frame]*(1-w) + left[next]*w))
		output[2*index+1] = float32(sample * (right[frame]*(1-w) + right[next]*w))
	}
	return worldAudio{samples: output, channels: 2}
}

func smoothWorldPan(gains []float64) []float64 {
	smoothed := make([]float64, len(gains))
	for frame, gain := range gains {
		smoothed[frame] = .25*gains[max(frame-1, 0)] + .5*gain + .25*gains[min(frame+1, len(gains)-1)]
	}
	return smoothed
}

// writeWorldProfileはUTAUTTS_WORLD_PROFILEがあれば段ごとの時間を追記する。
func writeWorldProfile(input phraseInput, timings map[string]float64, total time.Duration) error {
	path := os.Getenv("UTAUTTS_WORLD_PROFILE")
	if path == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open WORLD profile: %w", err)
	}
	profile := map[string]any{
		"frames": len(input.F0Curve), "units": len(input.Units),
		"total_ms": float64(total.Microseconds()) / 1000,
		"stages":   timings,
		// 旧キー。mix_msはjoins/warpを、synthesis_msはburstsを含む。
		"analysis_ms":  timings["analysis"],
		"mix_ms":       timings["mix"] + timings["joins"] + timings["warp"],
		"synthesis_ms": timings["synthesis"] + timings["bursts"],
	}
	encodeErr := json.NewEncoder(file).Encode(profile)
	closeErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	return closeErr
}

func prepareWorldUnits(ctx context.Context, engine worldEngine, input phraseInput, cache *worldFeatureCache, workers int) ([]preparedWorldUnit, error) {
	prepared := make([]preparedWorldUnit, len(input.Units))
	jobs := make([]worldAnalysisJob, 0, len(input.Units))
	jobByKey := make(map[string]int, len(input.Units))
	for index, item := range input.Units {
		key := item.CacheKey
		if key == "" {
			var size, modTime int64
			if info, err := os.Stat(item.Source); err == nil {
				size, modTime = info.Size(), info.ModTime().UnixNano()
			}
			key = fmt.Sprintf("%s|%d|%d|%d|%.4f|%.4f|%s", item.Source, input.SampleRate, size, modTime, item.OffsetMS, item.CutoffMS, item.FRQPath)
		}
		entry, found := cache.get(key)
		if found && (entry.sampleRate == 0 || entry.sampleRate == input.SampleRate) {
			prepared[index] = preparedWorldUnit{cached: entry}
			continue
		}
		if jobIndex, exists := jobByKey[key]; exists {
			jobs[jobIndex].indexes = append(jobs[jobIndex].indexes, index)
			continue
		}
		jobByKey[key] = len(jobs)
		jobs = append(jobs, worldAnalysisJob{key: key, item: item, indexes: []int{index}})
	}
	results := make([]worldAnalysisResult, len(jobs))
	parallelWorldWork(len(jobs), workers, func(jobIndex int) {
		job := jobs[jobIndex]
		if err := ctx.Err(); err != nil {
			results[jobIndex] = worldAnalysisResult{err: err}
			return
		}
		sampleRate, samples, err := readPCM16(job.item.Source)
		if err != nil {
			err = fmt.Errorf("read WORLD unit %q: %w", job.item.Source, err)
		} else if sampleRate != input.SampleRate {
			err = fmt.Errorf("WORLD unit sample rate is %d, expected %d", sampleRate, input.SampleRate)
		}
		var entry cachedWorldUnit
		if err == nil {
			entry, err = analyzeWorldUnit(engine, job.item, samples, sampleRate)
			if err != nil {
				err = fmt.Errorf("analyze WORLD unit %q: %w", job.item.Source, err)
			} else {
				entry.sampleRate = sampleRate
			}
		}
		results[jobIndex] = worldAnalysisResult{entry: entry, err: err}
	})
	for jobIndex, result := range results {
		if result.err != nil {
			return nil, result.err
		}
		job := jobs[jobIndex]
		cache.put(job.key, result.entry)
		for _, index := range job.indexes {
			prepared[index] = preparedWorldUnit{cached: result.entry}
		}
	}
	return prepared, nil
}

func mixWorldFeatures(input phraseInput, prepared []preparedWorldUnit, fftSize, workers int) worldFeatures {
	frames := len(input.F0Curve)
	bins := fftSize/2 + 1
	result := worldFeatures{
		Frames: frames, FFTSize: fftSize, F0: append([]float64(nil), input.F0Curve...),
		Spectrum: make([]float64, frames*bins), Aperiodicity: make([]float64, frames*bins),
	}
	dirty := make([]bool, frames)
	mixUnits := make([]worldMixUnit, len(input.Units))
	panned := false
	common := 0.0
	if len(input.levels) > 0 {
		common = medianWorldGain(prepared)
	}
	for index, item := range input.Units {
		mapping, ok := worldSpeechAnchors(item, prepared[index].cached.duration)
		left, right := pan.Gains(item.Pan)
		mixUnits[index] = worldMixUnit{speech: mapping, retimed: ok, gain: item.AmplitudeGain(),
			left2: left * left, right2: right * right}
		if common > 0 && prepared[index].cached.gain > 0 {
			mixUnits[index].gain *= common / prepared[index].cached.gain
		}
		panned = panned || item.Pan != 0
	}
	if panned {
		result.LeftGain, result.RightGain = make([]float64, frames), make([]float64, frames)
	}
	frameOffsets, frameUnits := worldFrameUnits(input)
	frameWorkers := workers
	if frames*bins < 32768 {
		frameWorkers = 1
	}
	parallelWorldWork(frames, frameWorkers, func(frame int) {
		voicedWeight, totalWeight, envelopeWeight := 0.0, 0.0, 0.0
		panPower, leftPower, rightPower := 0.0, 0.0, 0.0
		normalizeOverlap := false
		frameOffset := frame * bins
		dstSpec := result.Spectrum[frameOffset : frameOffset+bins]
		dstAp := result.Aperiodicity[frameOffset : frameOffset+bins]
		for bin := range dstSpec {
			dstSpec[bin] = 1e-12
			dstAp[bin] = 0
		}
		for _, unitIndex := range frameUnits[frameOffsets[frame]:frameOffsets[frame+1]] {
			item := input.Units[unitIndex]
			entry := prepared[unitIndex].cached
			timeMS := float64(frame) * worldFramePeriodMS
			localMS := timeMS - item.PositionMS
			if localMS < 0 || localMS > item.LengthMS {
				continue
			}
			weight := worldEnvelopeWeight(item, localMS)
			if weight <= 1e-6 {
				continue
			}
			if !item.LegacyMix {
				normalizeOverlap = true
			}
			mix := mixUnits[unitIndex]
			gain2 := mix.gain * mix.gain
			sourceMS := mapWorldFeatureTimePrepared(item, entry, localMS, mix.speech, mix.retimed)
			sourceFrame := sourceMS / worldFramePeriodMS
			left := min(max(0, int(math.Floor(sourceFrame))), entry.features.Frames-1)
			right := min(left+1, entry.features.Frames-1)
			fraction := sourceFrame - float64(left)
			oneMinusF := 1 - fraction
			voicedFrame := entry.features.F0[left]*oneMinusF+entry.features.F0[right]*fraction > 71
			effectiveWeight := weight * gain2
			envelopeWeight += weight
			totalWeight += effectiveWeight
			if voicedFrame {
				voicedWeight += effectiveWeight
			}
			leftOff, rightOff := left*bins, right*bins
			leftSpec := entry.features.Spectrum[leftOff : leftOff+bins]
			rightSpec := entry.features.Spectrum[rightOff : rightOff+bins]
			power := 0.0
			if !voicedFrame {
				for bin := 0; bin < bins; bin++ {
					ws := (leftSpec[bin]*oneMinusF + rightSpec[bin]*fraction) * effectiveWeight
					dstSpec[bin] += ws
					dstAp[bin] += ws
					if panned {
						power += ws
					}
				}
			} else {
				leftAp := entry.features.Aperiodicity[leftOff : leftOff+bins]
				rightAp := entry.features.Aperiodicity[rightOff : rightOff+bins]
				for bin := 0; bin < bins; bin++ {
					ws := (leftSpec[bin]*oneMinusF + rightSpec[bin]*fraction) * effectiveWeight
					ap := leftAp[bin]*oneMinusF + rightAp[bin]*fraction
					dstSpec[bin] += ws
					dstAp[bin] += ws * ap * ap
					if panned {
						power += ws
					}
				}
			}
			if panned {
				panPower += power
				leftPower += power * mix.left2
				rightPower += power * mix.right2
			}
			dirty[frame] = true
		}
		if normalizeOverlap && envelopeWeight > 1 {
			normalization := 1 / envelopeWeight
			for bin := 0; bin < bins; bin++ {
				dstSpec[bin] *= normalization
				dstAp[bin] *= normalization
			}
		}
		if !dirty[frame] || totalWeight <= 1e-12 {
			for bin := 0; bin < bins; bin++ {
				dstAp[bin] = 1
			}
		} else {
			for bin := 0; bin < bins; bin++ {
				ratio := dstAp[bin] / dstSpec[bin]
				if ratio <= 0 {
					dstAp[bin] = 0
				} else if ratio >= 1 {
					dstAp[bin] = 1
				} else {
					dstAp[bin] = math.Sqrt(ratio)
				}
			}
		}
		if totalWeight <= 1e-12 || voicedWeight*2 <= totalWeight {
			result.F0[frame] = 0
		}
		if panned {
			if panPower > 1e-12 {
				result.LeftGain[frame] = math.Sqrt(leftPower / panPower)
				result.RightGain[frame] = math.Sqrt(rightPower / panPower)
			} else {
				result.LeftGain[frame], result.RightGain[frame] = math.NaN(), math.NaN()
			}
		}
	})
	if panned {
		fillWorldPanGaps(result.LeftGain)
		fillWorldPanGaps(result.RightGain)
	}
	return result
}

// fillWorldPanGapsは原音のないフレームの音量を、いちばん近い原音のあるフレームからとる。
func fillWorldPanGaps(gains []float64) {
	previous := -1
	for frame, gain := range gains {
		if math.IsNaN(gain) {
			continue
		}
		start := 0
		if previous >= 0 {
			start = (previous + frame + 1) / 2
		}
		for gap := max(previous+1, 0); gap < frame; gap++ {
			if gap < start {
				gains[gap] = gains[previous]
			} else {
				gains[gap] = gain
			}
		}
		previous = frame
	}
	for gap := previous + 1; gap < len(gains); gap++ {
		if previous < 0 {
			gains[gap] = 1
		} else {
			gains[gap] = gains[previous]
		}
	}
}

// 重なりの加算順は元のunit順を保つ。
func worldFrameUnits(input phraseInput) ([]int, []int) {
	frames := len(input.F0Curve)
	type interval struct{ start, end int }
	ranges := make([]interval, len(input.Units))
	counts := make([]int, frames)
	for index, item := range input.Units {
		start, end := 0, frames
		if !math.IsNaN(item.PositionMS) && !math.IsInf(item.PositionMS, 0) {
			start = int(math.Max(0, math.Min(float64(frames), math.Ceil(item.PositionMS/worldFramePeriodMS)-1)))
			lastMS := item.PositionMS + item.LengthMS
			if !math.IsNaN(lastMS) && !math.IsInf(lastMS, 0) {
				end = int(math.Max(0, math.Min(float64(frames), math.Floor(lastMS/worldFramePeriodMS)+2)))
			}
		}
		ranges[index] = interval{start, end}
		for frame := start; frame < end; frame++ {
			counts[frame]++
		}
	}
	offsets := make([]int, frames+1)
	for frame, count := range counts {
		offsets[frame+1] = offsets[frame] + count
		counts[frame] = offsets[frame]
	}
	units := make([]int, offsets[frames])
	for index, span := range ranges {
		for frame := span.start; frame < span.end; frame++ {
			units[counts[frame]] = index
			counts[frame]++
		}
	}
	return offsets, units
}

// LegacyMixでもEnergyFactorを掛け、波形版・停止バーストの音量と揃える。
func (item Unit) AmplitudeGain() float64 {
	volume := item.Volume
	if (!item.VolumeSet && volume <= 0) || volume < 0 ||
		math.IsNaN(volume) || math.IsInf(volume, 0) {
		volume = 100
	}
	energy := item.EnergyFactor
	if energy <= 0 || math.IsNaN(energy) || math.IsInf(energy, 0) {
		energy = 1
	}
	return math.Min(1.5, math.Max(0, volume/100*energy))
}

// 時間写像がある場合は、その中で補正済みのoffset端数を再加算しない。
func mapWorldFeatureTime(item Unit, entry cachedWorldUnit, localMS float64) float64 {
	mapping, ok := worldSpeechAnchors(item, entry.duration)
	return mapWorldFeatureTimePrepared(item, entry, localMS, mapping, ok)
}

func mapWorldFeatureTimePrepared(item Unit, entry cachedWorldUnit, localMS float64, mapping worldSpeechMap, retimed bool) float64 {
	sourceMS := mapWorldSourceTimePrepared(item, entry.duration, localMS, mapping, retimed)
	if item.LegacyMix {
		return sourceMS
	}
	if !retimed {
		sourceMS += sourceShiftMS(item.OffsetMS)
	}
	return sourceMS
}

func worldCPUWorkers(tasks int) int {
	return min(max(1, tasks), max(1, runtime.GOMAXPROCS(0)))
}

func parallelWorldWork(tasks, workers int, work func(int)) {
	workers = min(max(1, workers), max(1, tasks))
	if workers == 1 {
		for index := 0; index < tasks; index++ {
			work(index)
		}
		return
	}
	jobs := make(chan int)
	var group sync.WaitGroup
	group.Add(workers)
	for range workers {
		go func() {
			defer group.Done()
			for index := range jobs {
				work(index)
			}
		}()
	}
	for index := 0; index < tasks; index++ {
		jobs <- index
	}
	close(jobs)
	group.Wait()
}

func medianWorldGain(prepared []preparedWorldUnit) float64 {
	gains := make([]float64, len(prepared))
	for i := range prepared {
		gains[i] = prepared[i].cached.gain
	}
	slices.Sort(gains)
	return gains[len(gains)/2]
}

func analyzeWorldUnit(engine worldEngine, item Unit, samples []float64, sampleRate int) (cachedWorldUnit, error) {
	if err := validateWorldSampleRate(sampleRate); err != nil {
		return cachedWorldUnit{}, err
	}
	hopSize := int(math.Round(worldFramePeriodMS * float64(sampleRate) / 1000))
	if hopSize <= 0 {
		return cachedWorldUnit{}, fmt.Errorf("WORLD unit sample rate %d is too low", sampleRate)
	}
	if len(samples) > maxWorldInt32 {
		return cachedWorldUnit{}, fmt.Errorf("WORLD unit sample count is out of range: %d", len(samples))
	}
	fullFrames := len(samples)/hopSize + 1
	startFrame := int(sourceFrameBaseMS(item.OffsetMS) / worldFramePeriodMS)
	endMS := SourceEndMS(float64(len(samples))*1000/float64(sampleRate), item.OffsetMS, item.CutoffMS)
	endFrame := min(fullFrames, int(math.Ceil(endMS/worldFramePeriodMS)))
	if endFrame <= startFrame || endFrame-startFrame < 2 {
		return cachedWorldUnit{}, fmt.Errorf("usable source region is too short")
	}
	trimStart := max(0, startFrame-2)
	trimEnd := min(fullFrames, endFrame+2)
	trimmed := make([]float64, (trimEnd-trimStart)*hopSize)
	sampleStart := trimStart * hopSize
	if sampleStart < len(samples) {
		copy(trimmed, samples[sampleStart:min(len(samples), trimEnd*hopSize)])
	}

	var inputF0 []float64
	if item.FRQPath != "" {
		if frq, err := readWorldFRQ(item.FRQPath); err == nil {
			fullF0 := sampleWorldFRQ(frq, fullFrames, hopSize, 71)
			inputF0 = append([]float64(nil), fullF0[trimStart:trimEnd]...)
		}
	}
	features, err := engine.Analyze(trimmed, sampleRate, inputF0)
	if err != nil {
		return cachedWorldUnit{}, err
	}

	applyVoicingStrength(trimmed, sampleRate, &features)

	left := startFrame - trimStart
	length := endFrame - startFrame
	features, err = sliceWorldFeatures(features, left, length)
	if err != nil {
		return cachedWorldUnit{}, err
	}
	gain := worldAutoGain(trimmed, samples, features.F0)
	for index := range features.Spectrum {
		features.Spectrum[index] *= gain * gain
	}
	return cachedWorldUnit{features: features, duration: float64(length) * worldFramePeriodMS, gain: gain}, nil
}

func sliceWorldFeatures(features worldFeatures, start, length int) (worldFeatures, error) {
	if start < 0 || length < 2 || start+length > features.Frames {
		return worldFeatures{}, fmt.Errorf("WORLD feature slice is outside analysis: %d+%d > %d", start, length, features.Frames)
	}
	bins := features.FFTSize/2 + 1
	return worldFeatures{
		Frames: length, FFTSize: features.FFTSize,
		F0:           append([]float64(nil), features.F0[start:start+length]...),
		Spectrum:     append([]float64(nil), features.Spectrum[start*bins:(start+length)*bins]...),
		Aperiodicity: append([]float64(nil), features.Aperiodicity[start*bins:(start+length)*bins]...),
	}, nil
}

func worldAutoGain(segment, source, f0 []float64) float64 {
	maxAbs := func(values []float64) float64 {
		var result float64
		for _, value := range values {
			result = math.Max(result, math.Abs(value))
		}
		return result
	}
	var voiced int
	for _, value := range f0 {
		if value > 71 {
			voiced++
		}
	}
	voicedRatio := float64(voiced) / float64(max(1, len(f0)))
	weight := 1 / (1 + math.Exp(5-10*voicedRatio))
	peak := maxAbs(segment)*weight + maxAbs(source)*(1-weight)
	if peak < 1e-3 {
		return 1
	}
	return math.Pow(0.5/peak, 0.86)
}

func mapWorldSourceTimePrepared(item Unit, sourceDuration, localMS float64, mapping worldSpeechMap, retimed bool) float64 {
	destinationMS := math.Max(0, item.SkipMS+localMS)
	if retimed {
		return mapping.sourceTime(destinationMS)
	}
	consonantSpeed := math.Pow(0.5, 1-item.ConsonantVelocity/100)
	sourceConsonant := min(math.Max(0, item.ConsonantMS), sourceDuration)
	destinationConsonant := sourceConsonant / consonantSpeed
	if destinationMS < destinationConsonant {
		return min(sourceDuration, destinationMS*consonantSpeed)
	}
	destinationVowel := math.Max(worldFramePeriodMS, item.RequiredLengthMS-destinationConsonant)
	sourceVowel := math.Max(0, sourceDuration-sourceConsonant)
	return min(sourceDuration, sourceConsonant+(destinationMS-destinationConsonant)*sourceVowel/destinationVowel)
}

func worldEnvelopeWeight(item Unit, localMS float64) float64 {
	if !item.LegacyMix && len(item.Envelope) >= 2 {
		// envelopeは先頭点基準、localMSは出力位置からの相対時間。
		x := localMS + item.Envelope[0].XMS
		for index := 0; index+1 < len(item.Envelope); index++ {
			left, right := item.Envelope[index], item.Envelope[index+1]
			if math.IsNaN(left.XMS) || math.IsInf(left.XMS, 0) || math.IsNaN(right.XMS) || math.IsInf(right.XMS, 0) {
				return 0
			}
			if x > right.XMS {
				continue
			}
			if right.XMS <= left.XMS {
				continue
			}
			fraction := (x - left.XMS) / (right.XMS - left.XMS)
			fraction = math.Max(0, math.Min(1, fraction))
			fraction = fraction * fraction * (3 - 2*fraction)
			return math.Max(0, math.Min(1, lerp(left.Y, right.Y, fraction)))
		}
		last := item.Envelope[len(item.Envelope)-1]
		if x < item.Envelope[0].XMS {
			return math.Max(0, math.Min(1, item.Envelope[0].Y))
		}
		return math.Max(0, math.Min(1, last.Y))
	}
	weight := 1.0
	if item.FadeInMS > 0 && localMS < item.FadeInMS {
		weight = localMS / item.FadeInMS
	}
	remaining := item.LengthMS - localMS
	if item.FadeOutMS > 0 && remaining < item.FadeOutMS {
		weight = math.Min(weight, remaining/item.FadeOutMS)
	}
	return weight
}

func lerp(left, right, fraction float64) float64 {
	return left + (right-left)*math.Max(0, math.Min(1, fraction))
}
