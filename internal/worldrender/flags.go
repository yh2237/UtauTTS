package worldrender

import (
	"math"
	"sort"
)

// applyWorldFlagsはWORLDの(F0, Spectrum, Aperiodicity)にフレーム単位の声質フラグを適用する。
// Flagsが空、または全フレーム中立のときは何も変更せず、既存出力とビット完全一致を保つ。
func applyWorldFlags(flags []FrameFlags, sampleRate int, features *worldFeatures) {
	if len(flags) == 0 || features == nil || features.Frames <= 0 || features.FFTSize < 2 || sampleRate <= 0 {
		return
	}
	width := features.FFTSize/2 + 1
	if len(features.Spectrum) < features.Frames*width || len(features.Aperiodicity) < features.Frames*width {
		return
	}
	hasActive := false
	needsRefF0 := false
	for frame := 0; frame < features.Frames; frame++ {
		fl := flags[min(frame, len(flags)-1)]
		if !fl.IsNeutral() {
			hasActive = true
		}
		if fl[FlagRobot] != 0 {
			needsRefF0 = true
		}
	}
	if !hasActive {
		return
	}

	var refF0 float64
	if needsRefF0 {
		refF0 = medianVoicedF0(features.F0)
	}
	nyquist := float64(sampleRate) * 0.5
	binHz := nyquist / float64(width-1)
	scratch := make([]float64, width)

	for frame := 0; frame < features.Frames; frame++ {
		fl := flags[min(frame, len(flags)-1)]
		if fl.IsNeutral() {
			continue
		}
		offset := frame * width
		sp := features.Spectrum[offset : offset+width]
		ap := features.Aperiodicity[offset : offset+width]

		f0 := 0.0
		if frame < len(features.F0) {
			f0 = features.F0[frame]
		}
		origVoiced := f0 >= 50
		if origVoiced {
			if fl[FlagRobot] > 0 && refF0 >= 50 {
				w := clampFlag(fl[FlagRobot], 0, 100) * 0.01
				f0 = f0*(1-w) + refF0*w
			}
			if fl[FlagPitchShiftCents] != 0 {
				f0 *= math.Pow(2, clampFlag(fl[FlagPitchShiftCents], -1200, 1200)/1200.0)
			}
			f0 = clampFlag(f0, 50, 1400)
			features.F0[frame] = f0
		}

		if fl[FlagGender] != 0 {
			applyGenderFlag(sp, scratch, width, fl[FlagGender])
		}
		if fl[FlagTension] != 0 && f0 >= 50 {
			applyTensionFlag(sp, width, f0, float64(sampleRate), fl[FlagTension])
		}
		if fl[FlagLowpass] > 0 {
			applyLowpassFlag(sp, width, binHz, fl[FlagLowpass])
		}
		if fl[FlagHighpass] > 0 {
			applyHighpassFlag(sp, width, binHz, fl[FlagHighpass])
		}

		if fl[FlagBreathiness] != 0 {
			applyBreathinessFlag(ap, width, binHz, f0, fl[FlagBreathiness])
		}
		if fl[FlagRobot] > 0 && origVoiced {
			scale := 1.0 - 0.35*clampFlag(fl[FlagRobot], 0, 100)*0.01
			for i := 0; i < width; i++ {
				ap[i] = clampFlag(ap[i]*scale, 1e-3, 1.0)
			}
		}
		if fl[FlagVowelBreathReduction] > 0 && origVoiced {
			scale := 1.0 - 0.9*clampFlag(fl[FlagVowelBreathReduction], 0, 100)*0.01
			for i := 0; i < width; i++ {
				ap[i] = clampFlag(ap[i]*scale, 1e-3, 1.0)
			}
		}
		if fl[FlagVoicingReduction] > 0 {
			applyVoicingReductionFlag(sp, ap, width, binHz, fl[FlagVoicingReduction])
		}
	}
}

func applyWorldPostWaveFlags(flags []FrameFlags, sampleRate int, wave []float64) {
	if len(flags) == 0 || len(wave) == 0 || sampleRate <= 0 {
		return
	}
	maxComp := 0.0
	for _, fl := range flags {
		maxComp = max(maxComp, fl[FlagPeakCompressor])
	}
	if maxComp > 0 {
		applyPeakCompressor(wave, sampleRate, maxComp)
	}
}

// applyPeakCompressorはUTAU標準Pフラグ（0..100）相当の音量均一化を行う。
func applyPeakCompressor(wave []float64, sampleRate int, strength float64) {
	p := clampFlag(strength, 0, 100) * 0.01
	if p <= 0 || len(wave) == 0 {
		return
	}
	// 40ms窓のスライディングRMSで局所音量を推定し、目標レベル（-12 dBFS ≈ 0.25）へ緩やかに寄せる。
	win := max(1, int(math.Round(float64(sampleRate)*0.04)))
	half := win / 2
	prefixSq := make([]float64, len(wave)+1)
	for i, v := range wave {
		prefixSq[i+1] = prefixSq[i] + v*v
	}
	const (
		targetRMS  = 0.24
		noiseFloor = 0.012
		maxGain    = 3.0
		minGain    = 0.35
	)
	for i, v := range wave {
		lo := max(0, i-half)
		hi := min(len(wave), i+half+1)
		rms := math.Sqrt((prefixSq[hi] - prefixSq[lo]) / float64(max(1, hi-lo)))
		if rms < noiseFloor {
			continue
		}
		desired := clampFlag(targetRMS/rms, minGain, maxGain)
		gain := math.Pow(desired, p*0.75)
		wave[i] = v * gain
	}
	// ピーク保護（-1 dBFS = 0.89 を上限にソフトリミット）。
	peak := 0.0
	for _, v := range wave {
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak > 0.96 {
		scale := 0.96 / peak
		for i := range wave {
			wave[i] *= scale
		}
	}
}

// applyGenderFlagはOpenUtau worldlineのShiftGender準拠。
// 出力bin iで入力bin i * 2^(g*0.01)を線形補間する。g>0で太く低い声質、g<0で細く高い声質。
func applyGenderFlag(sp, scratch []float64, width int, gender float64) {
	ratio := math.Pow(2, clampFlag(gender, -100, 100)*0.01)
	if ratio == 1 || ratio <= 0 || width < 2 {
		return
	}
	copy(scratch, sp)
	maxPos := float64(width - 1)
	for i := 0; i < width; i++ {
		pos := math.Min(float64(i)*ratio, maxPos)
		i1 := min(int(math.Floor(pos)), width-2)
		t := pos - float64(i1)
		sp[i] = scratch[i1]*(1-t) + scratch[i1+1]*t
	}
}

// applyTensionFlagはOpenUtau worldlineのGetTensionCoefficients準拠。
// F0基準で基音付近と中域倍音（4*F0〜約5.4kHz）のバランスを変え、7.5kHz以上は不変に保つ。
func applyTensionFlag(sp []float64, width int, f0, sampleRate, tension float64) {
	v := clampFlag(tension, -100, 100) * 0.01
	if v == 0 || f0 < 50 || width < 2 {
		return
	}
	s0 := -1.5 * v
	s1 := 2.0 * v
	if v < 0 {
		s1 = 4.0 * v
	}
	nyquist := sampleRate * 0.5
	binHz := nyquist / float64(width-1)
	k1 := f0
	k2 := math.Min(4.0*f0, 5000.0)
	k3 := math.Max(k2+200.0, 5400.0)
	k4 := 7500.0

	beforePower, afterPower := 0.0, 0.0
	for i := 0; i < width; i++ {
		hz := float64(i) * binHz
		logGain := tensionLogCurve(hz, k1, k2, k3, k4, s0, s1)
		gain := math.Exp(logGain)
		orig := sp[i]
		updated := orig * gain
		if hz >= 100 && hz <= 6000 {
			beforePower += orig
			afterPower += updated
		}
		sp[i] = updated
	}
	if beforePower > 0 && afterPower > 0 {
		norm := math.Sqrt(beforePower / afterPower)
		norm = clampFlag(norm, 0.5, 2.0)
		for i := 0; i < width; i++ {
			sp[i] *= norm
		}
	}
}

func tensionLogCurve(hz, k1, k2, k3, k4, s0, s1 float64) float64 {
	if hz <= k1 {
		return s0
	}
	if hz < k2 {
		t := (hz - k1) / math.Max(1, k2-k1)
		return s0 + (s1-s0)*(0.5-0.5*math.Cos(math.Pi*t))
	}
	if hz <= k3 {
		return s1
	}
	if hz < k4 {
		t := (hz - k3) / math.Max(1, k4-k3)
		return s1 * (0.5 + 0.5*math.Cos(math.Pi*t))
	}
	return 0
}

// applyLowpassFlagはUTAU標準のHフラグ（0..99）相当の高域減衰。
func applyLowpassFlag(sp []float64, width int, binHz, lowpass float64) {
	v := clampFlag(lowpass, 0, 99) / 99.0
	if v <= 0 {
		return
	}
	cutoffHz := 10000.0 * math.Pow(1200.0/10000.0, v)
	order := 2.0 + 2.0*v
	for i := 0; i < width; i++ {
		hz := float64(i) * binHz
		if hz <= 0 {
			continue
		}
		ratio := hz / cutoffHz
		sp[i] /= 1.0 + math.Pow(ratio, order)
	}
}

func applyHighpassFlag(sp []float64, width int, binHz, highpass float64) {
	v := clampFlag(highpass, 0, 99) / 99.0
	if v <= 0 {
		return
	}
	cutoffHz := 80.0 * math.Pow(1000.0/80.0, v)
	order := 2.0 + 2.0*v
	for i := 0; i < width; i++ {
		hz := math.Max(float64(i)*binHz, binHz*0.5)
		sp[i] /= 1.0 + math.Pow(cutoffHz/hz, order)
	}
}

// applyBreathinessFlagは高域限定（>=max(1000Hz, 2*f0)）で非周期性apを調整する。
// 低域のapは絶対に増やさないことで、話声での低域ノイズ（台風ノイズ）を防ぐ。
func applyBreathinessFlag(ap []float64, width int, binHz, f0, breathiness float64) {
	v := clampFlag(breathiness, -100, 100) * 0.01
	if v == 0 {
		return
	}
	lowFloor := math.Max(1000.0, 2.0*f0)
	fullStart := math.Max(1500.0, 2.5*f0)
	for i := 0; i < width; i++ {
		hz := float64(i) * binHz
		if hz <= lowFloor {
			continue
		}
		weight := 1.0
		if hz < fullStart {
			t := (hz - lowFloor) / math.Max(1, fullStart-lowFloor)
			weight = 0.5 - 0.5*math.Cos(math.Pi*t)
		}
		orig := ap[i]
		var updated float64
		if v > 0 {
			updated = orig + weight*v*0.55*(1.0-orig)
			if updated > 0.92 && orig <= 0.92 {
				updated = 0.92
			}
		} else {
			updated = orig * (1.0 + weight*v*0.85)
		}
		ap[i] = clampFlag(updated, 1e-3, 1.0)
	}
}

// applyVoicingReductionFlagはOpenUtau VOIC（Mv）相当のささやき化。
// reduction=100（Mv0）で非周期性を1.0へ寄せ、低域の唸りを抑えて自然なウィスパー声にする。
func applyVoicingReductionFlag(sp, ap []float64, width int, binHz, reduction float64) {
	u := clampFlag(reduction, 0, 100) * 0.01
	if u <= 0 {
		return
	}
	for i := 0; i < width; i++ {
		ap[i] = clampFlag(ap[i]+u*(1.0-ap[i]), 1e-3, 1.0)
		hz := float64(i) * binHz
		if hz < 350.0 {
			t := 1.0 - hz/350.0
			sp[i] *= math.Pow(10, -0.8*u*t) // 最大約-8dBの低域カットでこもりを防ぐ
		}
	}
}

// isWhisperDuringは、startMSからdurationMSの間のどこかでささやき化（Mv < 50）が掛かるかを返す。
func isWhisperDuring(flags []FrameFlags, startMS, durationMS float64) bool {
	if len(flags) == 0 {
		return false
	}
	first := max(0, int(math.Floor(startMS/FramePeriodMS)))
	last := min(len(flags)-1, int(math.Ceil((startMS+math.Max(0, durationMS))/FramePeriodMS)))
	for frame := min(first, len(flags)-1); frame <= last; frame++ {
		if flags[frame][FlagVoicingReduction] >= 50 {
			return true
		}
	}
	return false
}

func medianVoicedF0(f0 []float64) float64 {
	var voiced []float64
	for _, v := range f0 {
		if v >= 50 {
			voiced = append(voiced, v)
		}
	}
	if len(voiced) == 0 {
		return 0
	}
	sort.Float64s(voiced)
	return voiced[len(voiced)/2]
}

func clampFlag(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
