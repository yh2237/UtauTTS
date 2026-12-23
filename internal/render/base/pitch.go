package base

import (
	"math"
	"os"
	"runtime"
	"sort"
	"sync"

	"github.com/yh2237/UtauTTS/internal/pitch"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/audiodsp/wav"
)

// ApplyTonePitchは音高が指定されたとき、原音の高さの中央値がその音程になるよう係数を掛ける。
func ApplyTonePitch(synthesisPlan *plan.Plan, factors []float64, reference float64) {
	if synthesisPlan == nil || reference <= 0 {
		return
	}
	frequency, ok := voicebank.ToneFrequency(synthesisPlan.Tone)
	if !ok {
		return
	}
	for index := range factors {
		factors[index] *= frequency / reference
	}
}

func f0AtIndex(phones []RenderPhone, pitches, factors []float64, reference, timeMS float64, index int) float64 {
	if index >= len(pitches) {
		index = len(pitches) - 1
	}
	target := func(position int) float64 {
		value := pitches[position]
		if value <= 0 {
			value = reference
		}
		return value * factors[position]
	}
	value := target(index)
	if index+1 < len(pitches) && index+1 < len(phones) {
		left := phones[index].NoteStartMS
		right := phones[index+1].NoteStartMS
		if right > left {
			progress := math.Max(0, math.Min(1, (timeMS-left)/(right-left)))
			value = math.Exp(math.Log(value)*(1-progress) + math.Log(target(index+1))*progress)
		}
	}
	return value
}

func F0AtTime(phones []RenderPhone, pitches, factors []float64, reference, timeMS float64) float64 {
	if len(phones) == 0 || len(pitches) == 0 || len(factors) == 0 {
		return reference
	}
	index := 0
	for index+1 < len(phones) && phones[index+1].NoteStartMS <= timeMS {
		index++
	}
	return f0AtIndex(phones, pitches, factors, reference, timeMS, index)
}

func PitchBaseTrack(phones []RenderPhone, pitches, factors []float64, reference, startMS, frameMS float64, frames int) F0Track {
	hz := make([]float64, max(0, frames))
	if len(phones) == 0 || len(pitches) == 0 || len(factors) == 0 {
		for frame := range hz {
			hz[frame] = reference
		}
		return F0Track{StartMS: startMS, FrameMS: frameMS, Hz: hz}
	}
	index := 0
	for frame := range hz {
		timeMS := startMS + float64(frame)*frameMS
		if frameMS >= 0 {
			for index+1 < len(phones) && phones[index+1].NoteStartMS <= timeMS {
				index++
			}
			hz[frame] = f0AtIndex(phones, pitches, factors, reference, timeMS, index)
		} else {
			hz[frame] = F0AtTime(phones, pitches, factors, reference, timeMS)
		}
	}
	return F0Track{StartMS: startMS, FrameMS: frameMS, Hz: hz}
}

const unitPitchRampMS = 20.0

type unitPitchSpan struct {
	startMS, endMS, cents float64
}

type UnitPitch struct {
	spans        []unitPitchSpan
	prefixMaxEnd []float64
}

func NewUnitPitch(synthesisPlan *plan.Plan, applyPitch bool) *UnitPitch {
	if synthesisPlan == nil {
		return nil
	}
	var spans []unitPitchSpan
	for _, unit := range synthesisPlan.Units {
		factor := EffectiveUnitPitchFactor(unit, applyPitch)
		if unit.Role != "mora" || factor == 1 || unit.DurationMS <= 0 {
			continue
		}
		spans = append(spans, unitPitchSpan{startMS: unit.NoteStartMS, endMS: unit.NoteStartMS + unit.DurationMS, cents: 1200 * math.Log2(factor)})
	}
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool {
		return spans[i].startMS < spans[j].startMS
	})
	prefixMaxEnd := make([]float64, len(spans))
	maxEnd := spans[0].endMS
	for i, span := range spans {
		if span.endMS > maxEnd {
			maxEnd = span.endMS
		}
		prefixMaxEnd[i] = maxEnd
	}
	return &UnitPitch{spans: spans, prefixMaxEnd: prefixMaxEnd}
}

func (p *UnitPitch) FactorAt(timeMS float64) float64 {
	if p == nil || len(p.spans) == 0 {
		return 1
	}
	left, right := timeMS-unitPitchRampMS/2, timeMS+unitPitchRampMS/2
	limit := sort.Search(len(p.spans), func(i int) bool {
		return p.spans[i].startMS >= right
	})
	cents := 0.0
	for i := limit - 1; i >= 0; i-- {
		if p.prefixMaxEnd[i] <= left {
			break
		}
		span := p.spans[i]
		if overlap := math.Min(right, span.endMS) - math.Max(left, span.startMS); overlap > 0 {
			cents += span.cents * overlap / unitPitchRampMS
		}
	}
	return math.Pow(2, cents/1200)
}

func EstimateUnitPitch(unit plan.Unit, mono *wav.PCM) (float64, error) {
	key := unitPitchCacheKey{
		path: unit.Source, offset: math.Float64bits(unit.OffsetMS), cutoff: math.Float64bits(unit.CutoffMS),
		consonant: math.Float64bits(unit.ConsonantMS),
	}
	if info, err := os.Stat(unit.Source); err == nil {
		key.size = info.Size()
		key.modTime = info.ModTime().UnixNano()
	}
	globalUnitPitchCache.Lock()
	if element, found := globalUnitPitchCache.entries[key]; found {
		globalUnitPitchCache.order.MoveToFront(element)
		value := element.Value.(unitPitchCacheEntry).value
		globalUnitPitchCache.Unlock()
		return value, nil
	}
	globalUnitPitchCache.Unlock()

	trimStart, trimEnd, err := sourceaudio.TrimFrames(mono, unit.OffsetMS, unit.CutoffMS)
	if err != nil {
		return 0, err
	}
	start := trimStart + min(trimEnd-trimStart, MsToFrames(unit.ConsonantMS, mono.SampleRate))
	end := min(trimEnd, start+MsToFrames(180, mono.SampleRate))
	value := 0.0
	if end-start >= MsToFrames(30, mono.SampleRate) {
		value = pitch.EstimateMedian(pcmFloats(mono.Data[start:end]), mono.SampleRate)
	}

	globalUnitPitchCache.Lock()
	if element, found := globalUnitPitchCache.entries[key]; found {
		globalUnitPitchCache.order.MoveToFront(element)
		value = element.Value.(unitPitchCacheEntry).value
	} else {
		element := globalUnitPitchCache.order.PushFront(unitPitchCacheEntry{key: key, value: value})
		globalUnitPitchCache.entries[key] = element
		if globalUnitPitchCache.order.Len() > maxUnitPitchCacheEntries {
			oldest := globalUnitPitchCache.order.Back()
			delete(globalUnitPitchCache.entries, oldest.Value.(unitPitchCacheEntry).key)
			globalUnitPitchCache.order.Remove(oldest)
		}
	}
	globalUnitPitchCache.Unlock()
	return value, nil
}

func EffectiveUnitPitchFactor(unit plan.Unit, applyPitch bool) float64 {
	if !applyPitch || unit.PitchFactor <= 0 {
		return 1
	}
	return unit.PitchFactor
}

func PitchCurveFactorAt(curve *PitchCurve, timeMS float64) float64 {
	if curve == nil || curve.FrameMS <= 0 || len(curve.Cents) == 0 {
		return 1
	}
	return math.Pow(2, curve.CentsAt(timeMS)/1200)
}

func MedianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	values = append([]float64(nil), values...)
	sort.Float64s(values)
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return (values[middle-1] + values[middle]) / 2
}

func IdentityFactors(size int) []float64 {
	result := make([]float64, size)
	for index := range result {
		result[index] = 1
	}
	return result
}

func NonzeroFloats(values []float64) []float64 {
	result := make([]float64, 0, len(values))
	for _, value := range values {
		if value > 0 {
			result = append(result, value)
		}
	}
	return result
}

func AnalyzeIntonationFromPitches(synthesisPlan *plan.Plan, phones []RenderPhone, pitches []float64, strength float64) []float64 {
	factors := IdentityFactors(len(synthesisPlan.Units))
	strength = math.Max(0, math.Min(MaxIntonationStrength, strength))
	if strength == 0 {
		return factors
	}
	if synthesisPlan.SingleCV {
		pitches = StabilizeSingleCVPitches(synthesisPlan, pitches)
	} else {
		pitches = StabilizeWorldPitches(pitches)
	}
	pitches = append([]float64(nil), pitches...)
	for i, value := range pitches {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			pitches[i] = 0
		}
	}
	voiced := NonzeroFloats(pitches)
	reference := MedianFloat(voiced)
	if reference <= 0 {
		return factors
	}
	for i := range pitches {
		if pitches[i] <= 0 {
			continue
		}
		for pitches[i] > reference*1.6 {
			pitches[i] /= 2
		}
		for pitches[i] < reference/1.6 {
			pitches[i] *= 2
			if math.IsInf(pitches[i], 0) {
				pitches[i] = reference
				break
			}
		}
	}

	for start := 0; start < len(synthesisPlan.Units); {
		if synthesisPlan.Units[start].Role == "transition" {
			start++
			continue
		}
		end := start + 1
		lastPosition := synthesisPlan.Units[start].Position
		for end < len(synthesisPlan.Units) {
			unit := synthesisPlan.Units[end]
			if unit.Role == "transition" {
				end++
				continue
			}
			if unit.Position != lastPosition+1 {
				break
			}
			lastPosition = unit.Position
			end++
		}
		moraCount := 0
		for index := start; index < end; index++ {
			if synthesisPlan.Units[index].Role != "transition" {
				moraCount++
			}
		}
		moraIndex := 0
		for i := start; i < end; i++ {
			if synthesisPlan.Units[i].Role == "transition" {
				continue
			}
			position := 0.0
			if moraCount > 1 {
				position = float64(moraIndex) / float64(moraCount-1)
			}
			semitones := 0.3 - 0.8*position
			if moraIndex == 0 {
				semitones -= 0.35
			}
			if moraIndex == 1 {
				semitones += 0.25
			}
			target := reference * math.Pow(2, semitones/12)
			unit := &synthesisPlan.Units[i]
			unit.SourceF0Hz = pitches[i]
			if pitches[i] > 0 {
				effectiveStrength := strength
				if phones[i].Timing.Scale < 1 {
					effectiveStrength *= math.Max(0.25, phones[i].Timing.Scale)
				}
				factor := math.Pow(target/pitches[i], effectiveStrength)
				maxShift := 0.08 * math.Max(1, strength)
				factors[i] = math.Max(1-maxShift, math.Min(1+maxShift, factor))
				pitchFactor := unit.PitchFactor
				if pitchFactor <= 0 {
					pitchFactor = 1
				}
				unit.TargetF0Hz = pitches[i] * factors[i] * pitchFactor
			}
			unit.IntonationFactor = factors[i]
			moraIndex++
		}
		start = end
	}
	return factors
}

// StabilizeSingleCVPitchesは単独音の倍音/分周誤検出を近傍へ補正する。
func StabilizeSingleCVPitches(synthesisPlan *plan.Plan, values []float64) []float64 {
	base := StabilizeWorldPitches(values)
	result := append([]float64(nil), base...)
	if synthesisPlan == nil || !synthesisPlan.SingleCV {
		return result
	}
	for index, value := range result {
		if value <= 0 || index >= len(synthesisPlan.Units) || synthesisPlan.Units[index].Silent || synthesisPlan.Units[index].Role == "transition" {
			continue
		}
		context := singleCVPitchContext(synthesisPlan, base, index)
		if len(context) < 2 {
			continue
		}
		if !singleCVPitchContextReliable(context) {
			continue
		}
		reference := MedianFloat(context)
		if reference <= 0 {
			continue
		}
		ratio := value / reference
		if ratio >= .84 && ratio <= 1.19 {
			continue
		}
		best, bestDistance := value, math.Abs(math.Log2(ratio))
		for _, factor := range []float64{4.0 / 3, 3.0 / 2, 2, 3, 4, 3.0 / 4, 2.0 / 3, 1.0 / 2, 1.0 / 3, 1.0 / 4} {
			candidate := value * factor
			candidateRatio := candidate / reference
			if candidateRatio < .90 || candidateRatio > 1.10 {
				continue
			}
			distance := math.Abs(math.Log2(candidateRatio))
			if distance < bestDistance {
				best, bestDistance = candidate, distance
			}
		}
		if best == value {
			best = reference
		}
		result[index] = best
	}
	return result
}

func singleCVPitchContextReliable(values []float64) bool {
	if len(values) < 2 {
		return false
	}
	minimum, maximum := values[0], values[0]
	for _, value := range values[1:] {
		minimum = math.Min(minimum, value)
		maximum = math.Max(maximum, value)
	}
	return minimum > 0 && maximum/minimum <= 1.20
}

func singleCVPitchContext(synthesisPlan *plan.Plan, values []float64, index int) []float64 {
	result := make([]float64, 0, 5)
	for distance := 1; distance <= 2; distance++ {
		for _, neighbor := range []int{index - distance, index + distance} {
			if neighbor < 0 || neighbor >= len(values) || neighbor >= len(synthesisPlan.Units) {
				continue
			}
			unit := synthesisPlan.Units[neighbor]
			if unit.Silent || unit.Role == "transition" || unit.Position < 0 || unit.Position >= len(synthesisPlan.Morae) || values[neighbor] <= 0 {
				continue
			}
			if neighbor != index && math.Abs(float64(unit.Position-synthesisPlan.Units[index].Position)) > float64(distance) {
				continue
			}
			result = append(result, values[neighbor])
		}
	}
	return result
}

// StabilizeWorldPitchesは短い有声録音の倍音と分周誤検出を近い原音の高さへ補正する。
func StabilizeWorldPitches(values []float64) []float64 {
	result := append([]float64(nil), values...)
	reference := MedianFloat(NonzeroFloats(values))
	for index, value := range values {
		if value <= 0 {
			continue
		}
		if reference > 0 && value < reference*.67 {
			best, bestDistance := value, math.Inf(1)
			for _, factor := range []float64{2, 3, 4} {
				candidate := value * factor
				ratio := candidate / reference
				if ratio < .87 || ratio > 1.15 {
					continue
				}
				if distance := math.Abs(math.Log2(ratio)); distance < bestDistance {
					best, bestDistance = candidate, distance
				}
			}
			result[index] = best
		}
	}
	for index, value := range values {
		if value <= 0 || result[index] != value {
			continue
		}
		neighbor := nearestWorldPitch(result, index)
		if neighbor <= 0 {
			continue
		}
		ratio := value / neighbor
		if ratio < 1.35 {
			continue
		}
		factor := 2.0 / 3.0
		if ratio >= 1.8 {
			factor = 0.5
		}
		correctedRatio := ratio * factor
		if correctedRatio >= 0.87 && correctedRatio <= 1.15 {
			result[index] = value * factor
		}
	}
	return result
}

func nearestWorldPitch(values []float64, index int) float64 {
	for distance := 1; distance < len(values); distance++ {
		left := index - distance
		if left >= 0 && values[left] > 0 {
			return values[left]
		}
		right := index + distance
		if right < len(values) && values[right] > 0 {
			return values[right]
		}
	}
	return 0
}

func MeasureWorldPitches(synthesisPlan *plan.Plan, cache *SourceCache) ([]float64, int, error) {
	values := make([]float64, len(synthesisPlan.Units))
	sampleRate := 0
	type pitchJob struct {
		index int
		unit  plan.Unit
		mono  *wav.PCM
	}
	jobs := make([]pitchJob, 0, len(synthesisPlan.Units))
	for index, unit := range synthesisPlan.Units {
		if unit.Silent || unit.Role == "transition" {
			continue
		}
		mono, err := cache.LoadMono(unit.Source)
		if err != nil {
			return nil, 0, err
		}
		if sampleRate == 0 {
			sampleRate = mono.SampleRate
		}
		jobs = append(jobs, pitchJob{index: index, unit: unit, mono: mono})
	}
	errs := make([]error, len(jobs))
	measure := func(jobIndex int) {
		job := jobs[jobIndex]
		values[job.index], errs[jobIndex] = EstimateUnitPitch(job.unit, job.mono)
	}
	workers := min(len(jobs), max(1, runtime.GOMAXPROCS(0)))
	if workers <= 1 {
		for jobIndex := range jobs {
			measure(jobIndex)
		}
	} else {
		var group sync.WaitGroup
		group.Add(workers)
		for worker := 0; worker < workers; worker++ {
			go func(start int) {
				defer group.Done()
				for jobIndex := start; jobIndex < len(jobs); jobIndex += workers {
					measure(jobIndex)
				}
			}(worker)
		}
		group.Wait()
	}
	for _, err := range errs {
		if err != nil {
			return nil, 0, err
		}
	}
	if synthesisPlan.SingleCV {
		return StabilizeSingleCVPitches(synthesisPlan, values), sampleRate, nil
	}
	return StabilizeWorldPitches(values), sampleRate, nil
}
