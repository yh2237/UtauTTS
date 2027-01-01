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

	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/UtauTTS/internal/lifecycle"
	"github.com/yh2237/UtauTTS/internal/pan"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

type cachedWorldUnit struct {
	features worldFeatures
	duration float64
	gain     float64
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

type worldUnitRef struct{ phrase, unit int }

type worldAnalysisJob struct {
	key        string
	item       Unit
	sampleRate int
	refs       []worldUnitRef
	entry      cachedWorldUnit
	err        error
}

type worldAnalysis struct {
	ctx          context.Context
	engine       worldEngine
	inputs       []phraseInput
	envelopeOnly bool
}

type worldUnitCut struct {
	unit         worldAnalysisUnit
	sourcePeak   float64
	left, length int
	first, count int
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
	worldAnalysisStages = []worldPhraseStage{
		{"analysis", (*worldPhrasePipeline).analyze},
	}
	worldFeatureStages = []worldPhraseStage{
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

func newWorldPhrasePipeline(ctx context.Context, engine worldEngine, input phraseInput) (*worldPhrasePipeline, error) {
	if len(input.F0Curve) < 2 {
		return nil, fmt.Errorf("WORLD phrase has no frames")
	}
	return &worldPhrasePipeline{ctx: ctx, engine: engine, input: input, report: map[int]SpeechResult{}, timings: map[string]float64{}}, nil
}

func (p *worldPhrasePipeline) run(stages ...[]worldPhraseStage) error {
	for _, stage := range slices.Concat(stages...) {
		if err := lifecycle.Err(p.ctx); err != nil {
			return err
		}
		started := time.Now()
		if err := stage.run(p); err != nil {
			return fmt.Errorf("WORLD %s: %w", stage.name, err)
		}
		p.timings[stage.name] = float64(time.Since(started).Microseconds()) / 1000
	}
	return nil
}

func renderUtauTTSWorldPhrase(ctx context.Context, engine worldEngine, input phraseInput, cache *worldFeatureCache) (worldAudio, []SpeechResult, error) {
	started := time.Now()
	pipeline, err := newWorldPhrasePipeline(ctx, engine, input)
	if err != nil {
		return worldAudio{}, nil, err
	}
	pipeline.cache = cache
	if err := pipeline.run(worldAnalysisStages, worldFeatureStages, worldAudioStages); err != nil {
		return worldAudio{}, nil, err
	}
	results := pipeline.publish()
	if err := writeWorldProfile(input, pipeline.timings, time.Since(started)); err != nil {
		return worldAudio{}, nil, err
	}
	return pipeline.output(), results, nil
}

func measureWorldEnvelopes(ctx context.Context, engine worldEngine, inputs []phraseInput) ([]spectralenvelope.Track, error) {
	pipelines := make([]*worldPhrasePipeline, len(inputs))
	for i, input := range inputs {
		pipeline, err := newWorldPhrasePipeline(ctx, engine, input)
		if err != nil {
			return nil, err
		}
		pipelines[i] = pipeline
	}
	prepared, err := worldAnalysis{ctx: ctx, engine: engine, inputs: inputs, envelopeOnly: true}.prepare(nil)
	if err != nil {
		return nil, fmt.Errorf("WORLD analysis: %w", err)
	}
	tracks := make([]spectralenvelope.Track, len(inputs))
	for i, pipeline := range pipelines {
		if err := pipeline.use(prepared[i]); err != nil {
			return nil, fmt.Errorf("WORLD analysis: %w", err)
		}
		if err := pipeline.run(worldFeatureStages); err != nil {
			return nil, err
		}
		tracks[i] = envelopeTrack(inputs[i].levels, inputs[i].SampleRate, &pipeline.features)
	}
	return tracks, nil
}

func (p *worldPhrasePipeline) analyze() error {
	prepared, err := worldAnalysis{ctx: p.ctx, engine: p.engine, inputs: []phraseInput{p.input}}.prepare(p.cache)
	if err != nil {
		return err
	}
	return p.use(prepared[0])
}

func (p *worldPhrasePipeline) use(prepared []preparedWorldUnit) error {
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
	p.input.levels = applyEnvelopeTarget(p.input.envelope, p.input.levels, p.input.SampleRate, &p.features)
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

func (a worldAnalysis) prepare(cache *worldFeatureCache) ([][]preparedWorldUnit, error) {
	prepared := make([][]preparedWorldUnit, len(a.inputs))
	var jobs []worldAnalysisJob
	jobByKey := make(map[string]int)
	for phrase, input := range a.inputs {
		prepared[phrase] = make([]preparedWorldUnit, len(input.Units))
		for unit, item := range input.Units {
			key := item.CacheKey
			if key == "" {
				key = fmt.Sprintf("%s|%.4f|%.4f|%s", item.Source, item.OffsetMS, item.CutoffMS, item.FRQPath)
			}
			if entry, found := cache.get(key); found {
				prepared[phrase][unit] = preparedWorldUnit{cached: entry}
				continue
			}
			ref := worldUnitRef{phrase, unit}
			if job, exists := jobByKey[key]; exists {
				jobs[job].refs = append(jobs[job].refs, ref)
				continue
			}
			jobByKey[key] = len(jobs)
			jobs = append(jobs, worldAnalysisJob{key: key, item: item, sampleRate: input.SampleRate, refs: []worldUnitRef{ref}})
		}
	}
	if workers := worldCPUWorkers(len(jobs)); workers == 1 {
		a.run(jobs)
	} else {
		parallelWorldWork(len(jobs), workers, func(index int) { a.run(jobs[index : index+1]) })
	}
	for _, job := range jobs {
		if job.err != nil {
			return nil, job.err
		}
		cache.put(job.key, job.entry)
		for _, ref := range job.refs {
			prepared[ref.phrase][ref.unit] = preparedWorldUnit{cached: job.entry}
		}
	}
	return prepared, nil
}

func (a worldAnalysis) run(jobs []worldAnalysisJob) {
	options := worldAnalysisOptions{frameMS: worldFramePeriodMS, d4cThreshold: unitD4CThreshold}
	for len(jobs) > 0 {
		rate := jobs[0].sampleRate
		var cuts []worldUnitCut
		var units []worldAnalysisUnit
		for samples := 0; len(cuts) < len(jobs) && jobs[len(cuts)].sampleRate == rate && samples < int(worldBatchSeconds*float64(rate)); {
			job := &jobs[len(cuts)]
			cut := a.cut(job)
			if job.err != nil {
				jobs[0].err = job.err
				return
			}
			samples += len(cut.unit.samples)
			cuts, units = append(cuts, cut), append(units, cut.unit)
		}
		features, err := a.engine.Analyze(units, rate, options)
		for i, cut := range cuts {
			if err == nil {
				jobs[i].entry, err = cut.finish(features[i], rate)
			}
			if err != nil {
				jobs[i].err = fmt.Errorf("analyze WORLD unit %q: %w", jobs[i].item.Source, err)
				return
			}
		}
		jobs = jobs[len(cuts):]
	}
}

func (a worldAnalysis) cut(job *worldAnalysisJob) worldUnitCut {
	if job.err = lifecycle.Err(a.ctx); job.err != nil {
		return worldUnitCut{}
	}
	source, err := sourceaudio.Open(job.item.Source)
	if err != nil {
		job.err = fmt.Errorf("read WORLD unit %q: %w", job.item.Source, err)
		return worldUnitCut{}
	}
	if rate := source.PCM.SampleRate; rate != job.sampleRate {
		job.err = fmt.Errorf("WORLD unit sample rate is %d, expected %d", rate, job.sampleRate)
		return worldUnitCut{}
	}
	cut, err := cutWorldUnit(job.item, source)
	if err != nil {
		job.err = fmt.Errorf("analyze WORLD unit %q: %w", job.item.Source, err)
		return worldUnitCut{}
	}
	if a.envelopeOnly {
		cut.keep(a.usedFrames(job.refs, cut.length))
	}
	return cut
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
			left, right, fraction := worldSourceFrames(item, entry.duration, entry.features.Frames, localMS, mix.speech, mix.retimed)
			oneMinusF := 1 - fraction
			voicedFrame := entry.features.F0[left]*oneMinusF+entry.features.F0[right]*fraction > 71
			effectiveWeight := weight * gain2
			envelopeWeight += weight
			totalWeight += effectiveWeight
			if voicedFrame {
				voicedWeight += effectiveWeight
			}
			leftOff, rightOff := (left-entry.features.First)*bins, (right-entry.features.First)*bins
			leftSpec := entry.features.Spectrum[leftOff : leftOff+bins]
			rightSpec := entry.features.Spectrum[rightOff : rightOff+bins]
			if panned {
				power := 0.0
				for bin := 0; bin < bins; bin++ {
					power += leftSpec[bin]*oneMinusF + rightSpec[bin]*fraction
				}
				power *= effectiveWeight
				panPower += power
				leftPower += power * mix.left2
				rightPower += power * mix.right2
			}
			if !voicedFrame {
				for bin := 0; bin < bins; bin++ {
					ws := (leftSpec[bin]*oneMinusF + rightSpec[bin]*fraction) * effectiveWeight
					dstSpec[bin] += ws
					dstAp[bin] += ws
				}
			} else {
				leftAp := entry.features.Aperiodicity[leftOff : leftOff+bins]
				rightAp := entry.features.Aperiodicity[rightOff : rightOff+bins]
				for bin := 0; bin < bins; bin++ {
					ws := (leftSpec[bin]*oneMinusF + rightSpec[bin]*fraction) * effectiveWeight
					ap := leftAp[bin]*oneMinusF + rightAp[bin]*fraction
					dstSpec[bin] += ws
					dstAp[bin] += ws * ap * ap
				}
			}
			dirty[frame] = true
		}
		if normalizeOverlap && envelopeWeight > 1 {
			// 波形版と同じ比率で重なりを正規化する。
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
	for frame := 0; frame < frames; frame++ {
		if !dirty[frame] {
			result.F0[frame] = 0
			continue
		}
	}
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

func worldSourceFrames(item Unit, duration float64, frames int, localMS float64, mapping worldSpeechMap, retimed bool) (left, right int, fraction float64) {
	sourceFrame := mapWorldFeatureTimePrepared(item, duration, localMS, mapping, retimed) / worldFramePeriodMS
	left = min(max(0, int(math.Floor(sourceFrame))), frames-1)
	return left, min(left+1, frames-1), sourceFrame - float64(left)
}

// 時間写像がある場合は、その中で補正済みのoffset端数を再加算しない。
func mapWorldFeatureTime(item Unit, entry cachedWorldUnit, localMS float64) float64 {
	mapping, ok := worldSpeechAnchors(item, entry.duration)
	return mapWorldFeatureTimePrepared(item, entry.duration, localMS, mapping, ok)
}

func mapWorldFeatureTimePrepared(item Unit, duration, localMS float64, mapping worldSpeechMap, retimed bool) float64 {
	sourceMS := mapWorldSourceTimePrepared(item, duration, localMS, mapping, retimed)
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

func cutWorldUnit(item Unit, source *sourceaudio.Source) (worldUnitCut, error) {
	samples, sampleRate := source.Frames(), source.PCM.SampleRate
	if err := validateWorldSampleRate(sampleRate); err != nil {
		return worldUnitCut{}, err
	}
	hopSize := int(math.Round(worldFramePeriodMS * float64(sampleRate) / 1000))
	if hopSize <= 0 {
		return worldUnitCut{}, fmt.Errorf("WORLD unit sample rate %d is too low", sampleRate)
	}
	if samples > maxWorldInt32 {
		return worldUnitCut{}, fmt.Errorf("WORLD unit sample count is out of range: %d", samples)
	}
	fullFrames := samples/hopSize + 1
	startFrame := int(sourceFrameBaseMS(item.OffsetMS) / worldFramePeriodMS)
	endMS := SourceEndMS(float64(samples)*1000/float64(sampleRate), item.OffsetMS, item.CutoffMS)
	endFrame := min(fullFrames, int(math.Ceil(endMS/worldFramePeriodMS)))
	if endFrame <= startFrame || endFrame-startFrame < 2 {
		return worldUnitCut{}, fmt.Errorf("usable source region is too short")
	}
	trimStart := max(0, startFrame-2)
	trimEnd := min(fullFrames, endFrame+2)
	trimmed := make([]float64, (trimEnd-trimStart)*hopSize)
	copy(trimmed, source.Mono(min(samples, trimStart*hopSize), min(samples, trimEnd*hopSize)))

	var inputF0 []float64
	if item.FRQPath != "" {
		if frq, err := readWorldFRQ(item.FRQPath); err == nil {
			fullF0 := sampleWorldFRQ(frq, fullFrames, hopSize, 71)
			inputF0 = append([]float64(nil), fullF0[trimStart:trimEnd]...)
		}
	}
	length := endFrame - startFrame
	return worldUnitCut{unit: worldAnalysisUnit{samples: trimmed, inputF0: inputF0}, sourcePeak: source.Peak(), left: startFrame - trimStart, length: length, count: length}, nil
}

func (cut *worldUnitCut) keep(first, last int) {
	cut.first, cut.count = first, last-first
	cut.unit.first, cut.unit.frames = cut.left+first, cut.count
}

func (cut worldUnitCut) finish(features worldFeatures, sampleRate int) (cachedWorldUnit, error) {
	applyVoicingStrength(cut.unit.samples, sampleRate, &features)

	features, err := sliceWorldFeatures(features, cut.left, cut.length, cut.first, cut.count)
	if err != nil {
		return cachedWorldUnit{}, err
	}
	gain := worldAutoGain(cut.unit.samples, cut.sourcePeak, features.F0)
	for index := range features.Spectrum {
		features.Spectrum[index] *= gain * gain
	}
	return cachedWorldUnit{features: features, duration: float64(cut.length) * worldFramePeriodMS, gain: gain}, nil
}

func sliceWorldFeatures(features worldFeatures, start, length, first, count int) (worldFeatures, error) {
	from := start + first - features.First
	if start < 0 || length < 2 || start+length > features.Frames || from < 0 || from+count > features.spectrumFrames() {
		return worldFeatures{}, fmt.Errorf("WORLD feature slice is outside analysis: %d+%d > %d", start, length, features.Frames)
	}
	bins := features.FFTSize/2 + 1
	return worldFeatures{
		Frames: length, FFTSize: features.FFTSize, First: first,
		F0:           append([]float64(nil), features.F0[start:start+length]...),
		Spectrum:     slices.Clip(features.Spectrum[from*bins : (from+count)*bins]),
		Aperiodicity: slices.Clip(features.Aperiodicity[from*bins : (from+count)*bins]),
	}, nil
}

func (a worldAnalysis) usedFrames(refs []worldUnitRef, length int) (first, last int) {
	first = length
	duration := float64(length) * worldFramePeriodMS
	for _, ref := range refs {
		input := a.inputs[ref.phrase]
		item := input.Units[ref.unit]
		mapping, retimed := worldSpeechAnchors(item, duration)
		for frame := range len(input.F0Curve) {
			localMS := float64(frame)*worldFramePeriodMS - item.PositionMS
			if localMS < 0 || localMS > item.LengthMS || worldEnvelopeWeight(item, localMS) <= 1e-6 {
				continue
			}
			left, right, _ := worldSourceFrames(item, duration, length, localMS, mapping, retimed)
			first, last = min(first, left), max(last, right+1)
		}
	}
	if first >= last {
		return 0, 1
	}
	return first, last
}

func worldAutoGain(segment []float64, sourcePeak float64, f0 []float64) float64 {
	var voiced int
	for _, value := range f0 {
		if value > 71 {
			voiced++
		}
	}
	voicedRatio := float64(voiced) / float64(max(1, len(f0)))
	weight := 1 / (1 + math.Exp(5-10*voicedRatio))
	peak := acoustic.Peak(segment)*weight + sourcePeak*(1-weight)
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
