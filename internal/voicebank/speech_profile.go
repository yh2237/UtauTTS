package voicebank

import (
	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/pitch"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
	"math"
	"os"
	"sort"
)

type SpeechProfile struct {
	Version                    int     `json:"version"`
	SourceSize                 int64   `json:"source_size"`
	SourceModTime              int64   `json:"source_mod_time"`
	TrimmedLengthMS            float64 `json:"trimmed_length_ms"`
	VowelTailMS                float64 `json:"vowel_tail_ms"`
	OriginalFixedMS            float64 `json:"original_fixed_ms"`
	SuggestedFixedMS           float64 `json:"suggested_fixed_ms"`
	StableStartMS              float64 `json:"stable_start_ms"`
	StableEndMS                float64 `json:"stable_end_ms"`
	ActivityStartMS            float64 `json:"activity_start_ms,omitempty"`
	ActivityEndMS              float64 `json:"activity_end_ms,omitempty"`
	ActivityConfidence         float64 `json:"activity_confidence,omitempty"`
	VoicingStartMS             float64 `json:"voicing_start_ms,omitempty"`
	VoicingConfidence          float64 `json:"voicing_confidence,omitempty"`
	TransitionStartMS          float64 `json:"transition_start_ms,omitempty"`
	TransitionEndMS            float64 `json:"transition_end_ms,omitempty"`
	TransitionConfidence       float64 `json:"transition_confidence,omitempty"`
	TransientMS                float64 `json:"transient_ms,omitempty"`
	TransientConfidence        float64 `json:"transient_confidence,omitempty"`
	TransientDurationMS        float64 `json:"transient_duration_ms,omitempty"`
	ReleaseTransientMS         float64 `json:"release_transient_ms,omitempty"`
	ReleaseTransientConfidence float64 `json:"release_transient_confidence,omitempty"`
	ReleaseTransientDurationMS float64 `json:"release_transient_duration_ms,omitempty"`
	CodaBurstMS                float64 `json:"coda_burst_ms,omitempty"`
	CodaBurstConfidence        float64 `json:"coda_burst_confidence,omitempty"`
	PreutteranceRiseDB         float64 `json:"-"`
	ClosureStartMS             float64 `json:"-"`
	ClosureEndMS               float64 `json:"-"`
	F0Hz                       float64 `json:"f0_hz"`
	RMSDB                      float64 `json:"rms_db"`
	VoicedRatio                float64 `json:"voiced_ratio"`
	Confidence                 float64 `json:"confidence"`
	Applied                    bool    `json:"applied"`
	Reason                     string  `json:"reason"`
}

func (b *Bank) ClearSpeechProfiles() {
	b.validationMu.Lock()
	defer b.validationMu.Unlock()
	b.speechProfiles = nil
}

func (b *Bank) CalibrateSpeech(entry oto.Entry) SpeechProfile {
	result := SpeechProfile{Version: 4, OriginalFixedMS: entry.Fixed, SuggestedFixedMS: entry.Fixed, Reason: "source-unavailable"}
	info, err := os.Stat(entry.Filename)
	if err != nil {
		return result
	}
	result.SourceSize = info.Size()
	result.SourceModTime = info.ModTime().UnixNano()
	b.validationMu.Lock()
	cached, ok := b.speechProfiles[entry]
	b.validationMu.Unlock()
	if ok && cached.SourceSize == result.SourceSize && cached.SourceModTime == result.SourceModTime {
		return cached
	}
	pcm, wave, err := sourceaudio.TrimmedMono(entry.Filename, entry.Offset, entry.Blank)
	if err == nil {
		result = measureSpeechProfile(wave, pcm.SampleRate, entry, result)
	}
	b.validationMu.Lock()
	defer b.validationMu.Unlock()
	if b.speechProfiles == nil {
		b.speechProfiles = make(map[oto.Entry]SpeechProfile)
	} else if len(b.speechProfiles) >= 4096 {
		if _, exists := b.speechProfiles[entry]; !exists {
			for key := range b.speechProfiles {
				delete(b.speechProfiles, key)
				break
			}
		}
	}
	b.speechProfiles[entry] = result
	return result
}

func measureSpeechProfile(wave []float64, rate int, entry oto.Entry, result SpeechProfile) SpeechProfile {
	result.Reason = "no-stable-voicing"
	if rate <= 0 || len(wave) < 32 || math.IsNaN(entry.Fixed) || math.IsInf(entry.Fixed, 0) {
		return result
	}
	result.TrimmedLengthMS = float64(len(wave)) * 1000 / float64(rate)
	result.VowelTailMS = math.Max(0, result.TrimmedLengthMS-math.Max(0, entry.Fixed))
	stride := max(1, rate/8000)
	samples := make([]float64, 0, len(wave)/stride)
	for i := 0; i+stride <= len(wave); i += stride {
		sum := 0.0
		for _, v := range wave[i : i+stride] {
			sum += v
		}
		samples = append(samples, sum/float64(stride))
	}
	sampleRate := rate / stride
	result.ActivityStartMS, result.ActivityEndMS, result.ActivityConfidence = measureSpeechActivity(samples, sampleRate, false)
	if result.ActivityConfidence == 0 && stride > 1 {
		result.ActivityStartMS, result.ActivityEndMS, result.ActivityConfidence = measureSpeechActivity(wave, rate, true)
	}
	result.TransientMS, result.TransientDurationMS, result.TransientConfidence = measureSpeechTransient(samples, sampleRate, entry.Preutterance)
	if entry.Fixed > entry.Preutterance+20 {
		result.ReleaseTransientMS, result.ReleaseTransientDurationMS, result.ReleaseTransientConfidence = measureSpeechTransient(samples, sampleRate, entry.Fixed)
	}
	result.CodaBurstMS, result.CodaBurstConfidence = measureCodaBurst(samples, sampleRate, entry.Preutterance)
	result.PreutteranceRiseDB = measurePreutteranceRise(wave, rate, entry.Preutterance)
	result.ClosureStartMS, result.ClosureEndMS = measureClosure(wave, rate, entry.Preutterance)
	frame := max(16, sampleRate*40/1000)
	hop := max(1, sampleRate*5/1000)
	left := int(math.Max(entry.Preutterance, entry.Fixed-25) * float64(sampleRate) / 1000)
	right := min(len(samples)-frame, int((entry.Fixed+120)*float64(sampleRate)/1000))
	count, voiced, run := 0, 0, 0
	priorF0, priorDB := 0.0, 0.0
	bestStart, bestEnd, firstVoiced := -1, -1, -1
	sumF0, sumDB := 0.0, 0.0
	var detector pitch.Detector
	for start := max(0, left); start <= right; start += hop {
		segment := samples[start : start+frame]
		f0 := detector.Estimate(segment, sampleRate)
		db := acoustic.DB(acoustic.RMS(segment))
		count++
		stable := f0 > 0 && db > -50
		if stable {
			voiced++
			if firstVoiced < 0 {
				firstVoiced = start
			}
			sumF0 += f0
			sumDB += db
		}
		if stable && (run == 0 || (math.Abs(1200*math.Log2(f0/priorF0)) < 120 && math.Abs(db-priorDB) < 4)) {
			run++
		} else if stable {
			run = 1
		} else {
			run = 0
		}
		if run >= 3 && bestStart < 0 {
			bestStart = start - 2*hop
		}
		if bestStart >= 0 {
			if run < 3 {
				break
			}
			bestEnd = start + frame
		}
		priorF0, priorDB = f0, db
	}
	if count > 0 {
		result.VoicedRatio = float64(voiced) / float64(count)
	}
	if voiced > 0 {
		result.F0Hz = sumF0 / float64(voiced)
		result.RMSDB = sumDB / float64(voiced)
	}
	if bestStart < 0 {
		return result
	}
	result.StableStartMS = float64(bestStart) * 1000 / float64(sampleRate)
	result.StableEndMS = float64(bestEnd) * 1000 / float64(sampleRate)
	result.Confidence = result.VoicedRatio * math.Min(1, (result.StableEndMS-result.StableStartMS)/60)
	if firstVoiced >= 0 {
		result.VoicingStartMS = float64(firstVoiced) * 1000 / float64(sampleRate)
		result.VoicingConfidence = math.Min(1, float64(voiced)/3)
		result.TransitionStartMS = result.VoicingStartMS
		result.TransitionEndMS = result.StableStartMS
		if result.TransitionEndMS >= result.TransitionStartMS {
			result.TransitionConfidence = math.Min(result.VoicingConfidence, result.Confidence)
		}
	}
	result.SuggestedFixedMS = math.Max(entry.Preutterance, math.Max(entry.Fixed-20, math.Min(entry.Fixed+20, result.StableStartMS+20)))
	result.Applied = result.Confidence >= 0.8 && entry.Fixed >= entry.Preutterance && result.SuggestedFixedMS <= float64(len(wave))*1000/float64(rate)-30
	if result.Applied {
		result.Reason = "stable-voicing-near-oto"
	} else {
		result.SuggestedFixedMS = entry.Fixed
		result.Reason = "low-confidence"
	}
	return result
}

func measureSpeechActivity(samples []float64, sampleRate int, fullBand bool) (float64, float64, float64) {
	if sampleRate <= 0 || len(samples) < sampleRate/50 {
		return 0, 0, 0
	}
	window := max(8, sampleRate*5/1000)
	hop := max(1, sampleRate*2/1000)
	levels := make([]float64, 0, len(samples)/hop)
	for start := 0; start+window <= len(samples); start += hop {
		levels = append(levels, acoustic.DB(acoustic.RMS(samples[start:start+window])))
	}
	if len(levels) < 5 {
		return 0, 0, 0
	}
	sorted := append([]float64(nil), levels...)
	sort.Float64s(sorted)
	noise := sorted[max(0, len(sorted)/10)]
	peak := sorted[len(sorted)-1]
	threshold := math.Min(-38, noise+10)
	if fullBand {
		last := len(levels) - 1
		noise = min(noise, max(levels[0], levels[1]), max(levels[last-1], levels[last]))
		if peak < -55 || peak-noise < 8 {
			return 0, 0, 0
		}
		threshold = math.Max(-65, math.Min(noise+6, peak-6))
	}
	if peak-threshold < 6 {
		return 0, 0, 0
	}
	first, last := -1, -1
	for index := 1; index+1 < len(levels); index++ {
		if levels[index-1] >= threshold && levels[index] >= threshold && levels[index+1] >= threshold {
			if first < 0 {
				first = index - 1
			}
			last = index + 1
		}
	}
	if first < 0 {
		return 0, 0, 0
	}
	confidence := math.Max(0, math.Min(1, (peak-threshold)/20))
	return float64(first*hop) * 1000 / float64(sampleRate),
		float64(last*hop+window) * 1000 / float64(sampleRate), confidence
}

func measureSpeechTransient(samples []float64, sampleRate int, anchorMS float64) (float64, float64, float64) {
	if sampleRate <= 0 || len(samples) < 32 || anchorMS <= 0 {
		return 0, 0, 0
	}
	window := max(4, sampleRate*3/1000)
	hop := max(1, sampleRate/1000)
	center := int(anchorMS * float64(sampleRate) / 1000)
	left := max(1, center-sampleRate*45/1000)
	right := min(len(samples)-window, center+sampleRate*3/1000)
	if right <= left {
		return 0, 0, 0
	}
	values := make([]float64, 0, (right-left)/hop+1)
	bestStart, best := left, 0.0
	for start := left; start <= right; start += hop {
		sum := 0.0
		for index := start; index < start+window; index++ {
			delta := samples[index] - samples[index-1]
			sum += delta * delta
		}
		value := math.Sqrt(sum / float64(window))
		values = append(values, value)
		if value > best {
			best, bestStart = value, start
		}
	}
	if best <= 1e-8 || len(values) < 3 {
		return 0, 0, 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	baseline := sorted[len(sorted)/2]
	ratio := best / math.Max(1e-8, baseline)
	confidence := math.Max(0, math.Min(1, (ratio-1)/4))
	if confidence < .25 {
		return 0, 0, confidence
	}
	threshold := baseline + (best-baseline)*.35
	bestIndex := min(len(values)-1, max(0, (bestStart-left)/hop))
	first, last := bestIndex, bestIndex
	for first > 0 && values[first-1] >= threshold {
		first--
	}
	for last+1 < len(values) && values[last+1] >= threshold {
		last++
	}
	durationMS := float64((last-first)*hop+window) * 1000 / float64(sampleRate)
	return float64(bestStart+window/2) * 1000 / float64(sampleRate), durationMS, confidence
}

// 語末閉鎖音の破裂位置。高域（1次差分）の強さが原音の大きい部分より15dB以上下がった区間（閉鎖）が50ms続いた直後に、
// 15ms以内で10dB以上上がる所を破裂とみなし、先行発声の60ms前以降で最後のものを返す。有声閉鎖音は閉鎖中も声が続くため、
// 全体の音量ではなく高域で見る。
func measureCodaBurst(samples []float64, sampleRate int, preMS float64) (float64, float64) {
	window := max(8, sampleRate/100)
	hop := max(1, sampleRate/200)
	if sampleRate <= 0 || len(samples) < window+hop*4 {
		return 0, 0
	}
	var hf []float64
	for start := 1; start+window <= len(samples); start += hop {
		sum := 0.0
		for i := start; i < start+window; i++ {
			d := samples[i] - samples[i-1]
			sum += d * d
		}
		hf = append(hf, 10*math.Log10(sum/float64(window)+1e-12))
	}
	sorted := append([]float64(nil), hf...)
	sort.Float64s(sorted)
	reference := sorted[len(sorted)*9/10]
	closureFrames := max(1, 50*sampleRate/1000/hop)
	riseFrames := max(1, 15*sampleRate/1000/hop)
	first := max(closureFrames, int((preMS-60)*float64(sampleRate)/1000)/hop)
	burstMS, confidence := 0.0, 0.0
	for i := first; i+riseFrames < len(hf); i++ {
		quiet := true
		floor := math.Inf(1)
		for j := i - closureFrames; j < i; j++ {
			if hf[j] > reference-15 {
				quiet = false
				break
			}
			floor = math.Min(floor, hf[j])
		}
		if !quiet {
			continue
		}
		peak := math.Inf(-1)
		for j := i; j <= i+riseFrames; j++ {
			peak = math.Max(peak, hf[j])
		}
		if rise := peak - floor; rise >= 10 && hf[i] > hf[i-1]+3 {
			burstMS = float64(i*hop+window/2) * 1000 / float64(sampleRate)
			confidence = math.Min(1, rise/20)
		}
	}
	return burstMS, confidence
}

func measurePreutteranceRise(wave []float64, rate int, preMS float64) float64 {
	window, hop := max(1, rate/200), max(1, rate/1000)
	strongest := func(fromMS, toMS float64) float64 {
		peak := 1e-12
		for start := max(1, int((preMS+fromMS)*float64(rate)/1000)); start+window <= min(len(wave), int((preMS+toMS)*float64(rate)/1000)); start += hop {
			sum := 0.0
			for i := start; i < start+window; i++ {
				delta := wave[i] - wave[i-1]
				sum += delta * delta
			}
			peak = math.Max(peak, sum/float64(window))
		}
		return peak
	}
	return 10 * math.Log10(strongest(-8, 22)/strongest(-35, -8))
}

func measureClosure(wave []float64, rate int, preMS float64) (float64, float64) {
	const windowMS = 5
	pre := int(preMS)
	last := int(float64(len(wave))*1000/float64(rate)) - windowMS
	levels := make([]float64, min(max(0, last), max(0, pre+130)))
	for ms := max(0, pre-130); ms < len(levels); ms++ {
		first, end := max(1, ms*rate/1000), min(len(wave), (ms+windowMS)*rate/1000)
		sum := 0.0
		for i := first; i < end; i++ {
			delta := wave[i] - wave[i-1]
			sum += delta * delta
		}
		levels[ms] = sum / float64(max(1, end-first))
	}
	loudest := 0.0
	for from := max(0, pre-130); from+20 <= min(len(levels), pre-20); from++ {
		sum := 0.0
		for _, v := range levels[from : from+20] {
			sum += v
		}
		loudest = max(loudest, sum/20)
	}
	if loudest <= 0 {
		return 0, 0
	}
	threshold := loudest * math.Pow(10, -1.4)
	start, end := max(0, pre-100), len(levels)
	quiet := func(ms int) bool {
		for i := ms; i < min(end, ms+4); i++ {
			if levels[i] < threshold {
				return true
			}
		}
		return false
	}
	for from := start; from < min(end, pre+30); from++ {
		if levels[from] >= threshold {
			continue
		}
		to := from
		for to < end && quiet(to) {
			to++
		}
		if to-from >= 15 && to >= pre-45 {
			if to >= end-5 {
				return float64(from), 0
			}
			return float64(from), float64(to)
		}
		from = to
	}
	return 0, 0
}

func (profile *SpeechProfile) OnsetMS(preutterance float64) float64 {
	if profile == nil || profile.VoicingConfidence < .65 || profile.TransitionConfidence < .65 ||
		profile.VoicingStartMS <= 0 || math.Abs(profile.VoicingStartMS-preutterance) > 25 {
		return preutterance
	}
	return profile.VoicingStartMS
}
