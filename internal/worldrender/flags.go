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
	needsEndBreath := false
	for frame := 0; frame < features.Frames; frame++ {
		fl := flags[min(frame, len(flags)-1)]
		if !fl.IsNeutral() {
			hasActive = true
		}
		if fl[FlagRobot] != 0 || fl[FlagPitchAmplitude] != 0 {
			needsRefF0 = true
		}
		if fl[FlagEndBreathiness] != 0 {
			needsEndBreath = true
		}
	}
	if !hasActive {
		return
	}

	var refF0 float64
	if needsRefF0 {
		refF0 = medianVoicedF0(features.F0)
	}
	var endBreathRamp []float64
	if needsEndBreath {
		endBreathRamp = computePhraseEndRamp(features.F0)
	}

	nyquist := float64(sampleRate) * 0.5
	binHz := nyquist / float64(width-1)
	scratch := make([]float64, width)
	logScratch := make([]float64, width)
	prefixScratch := make([]float64, width+1)
	frameSec := features.FramePeriodMS * 0.001
	if frameSec <= 0 {
		frameSec = FramePeriodMS * 0.001
	}

	for frame := 0; frame < features.Frames; frame++ {
		fl := flags[min(frame, len(flags)-1)]
		if fl.IsNeutral() {
			continue
		}
		offset := frame * width
		sp := features.Spectrum[offset : offset+width]
		ap := features.Aperiodicity[offset : offset+width]
		tSec := float64(frame) * frameSec

		// 1) ピッチ系フラグ（t, W, Mp, MG, MC の F0 変化）を先に適用する。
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
			if fl[FlagPitchJitter] > 0 {
				f0 *= math.Pow(2, pitchJitterCents(tSec, fl[FlagPitchJitter])/1200.0)
			}
			if fl[FlagGrowl] > 0 {
				// 10msフレーム周期（Nyquist=50Hz）に収まる約23Hzの非対称ピッチ揺れ。
				g := clampFlag(fl[FlagGrowl], 0, 100) * 0.01
				phase := 2 * math.Pi * 23.0 * tSec
				dip := 0.5 * (1 - math.Cos(phase))
				cents := -g * 95.0 * dip * dip
				f0 *= math.Pow(2, cents/1200.0)
			}
			if fl[FlagCoarseness] > 0 {
				c := clampFlag(fl[FlagCoarseness], 0, 100) * 0.01
				cents := c * 22.0 * deterministicRipple(frame)
				f0 *= math.Pow(2, cents/1200.0)
			}
			f0 = clampFlag(f0, 50, 1400)
			features.F0[frame] = f0
		}

		// 2) スペクトル包絡系フラグ（Mo, g, ME, Mr, Mt, H, C, b, A, MC のシマー）。
		if fl[FlagMouth] != 0 {
			applyMouthFlag(sp, scratch, width, binHz, nyquist, fl[FlagMouth])
		}
		if fl[FlagGender] != 0 {
			applyGenderFlag(sp, scratch, width, fl[FlagGender])
		}
		if fl[FlagFormantEmphasis] != 0 {
			applyFormantEmphasisFlag(sp, logScratch, prefixScratch, width, binHz, fl[FlagFormantEmphasis])
		}
		if fl[FlagResonance] != 0 {
			applyResonanceFlag(sp, width, binHz, fl[FlagResonance])
		}
		if fl[FlagTension] != 0 && f0 >= 50 {
			applyTensionFlag(sp, width, f0, float64(sampleRate), fl[FlagTension])
		}
		if fl[FlagLowpass] > 0 {
			applyLowpassFlag(sp, width, binHz, fl[FlagLowpass])
		}
		if fl[FlagSoftness] > 0 {
			applySoftnessFlag(sp, width, binHz, fl[FlagSoftness])
		}
		if fl[FlagConsonantGain] != 0 && !origVoiced {
			applyConsonantGainFlag(sp, width, fl[FlagConsonantGain])
		}
		if fl[FlagPitchAmplitude] != 0 && origVoiced && refF0 >= 50 {
			applyPitchAmplitudeFlag(sp, width, f0, refF0, fl[FlagPitchAmplitude])
		}
		if fl[FlagCoarseness] > 0 && origVoiced {
			c := clampFlag(fl[FlagCoarseness], 0, 100) * 0.01
			shimmer := math.Pow(10, c*2.2*deterministicRipple(frame+17)/10.0)
			for i := 0; i < width; i++ {
				sp[i] *= shimmer
			}
		}

		// 3) 非周期性・息・ささやき系フラグ（B/Mb, eb, MC, W, VO）。
		effBreath := fl[FlagBreathiness]
		if fl[FlagEndBreathiness] > 0 && frame < len(endBreathRamp) && endBreathRamp[frame] > 0 {
			ramp := endBreathRamp[frame]
			eb := clampFlag(fl[FlagEndBreathiness], 0, 100)
			effBreath = clampFlag(effBreath+ramp*eb, -100, 100)
			// 句末の息抜けに合わせてわずかに音量を落とす。
			fade := 1.0 - 0.35*ramp*(eb*0.01)
			for i := 0; i < width; i++ {
				sp[i] *= fade
			}
		}
		if effBreath != 0 {
			applyBreathinessFlag(ap, width, binHz, f0, effBreath)
		}
		if fl[FlagCoarseness] > 0 && origVoiced {
			applyBreathinessFlag(ap, width, binHz, f0, fl[FlagCoarseness]*0.45)
		}
		if fl[FlagRobot] > 0 && origVoiced {
			w := clampFlag(fl[FlagRobot], 0, 100) * 0.01
			scale := 1.0 - 0.35*w
			for i := 0; i < width; i++ {
				ap[i] = clampFlag(ap[i]*scale, 1e-3, 1.0)
			}
		}
		if fl[FlagVoicingReduction] > 0 {
			applyVoicingReductionFlag(sp, ap, width, binHz, fl[FlagVoicingReduction])
		}
	}
}

// applyWorldPostWaveFlagsは合成後の44.1kHz波形に対してMG（グロウル）の高解像度うなりと
// P（ピークコンプレッサ）を適用する。どちらも未指定（0）なら完全スキップ。
func applyWorldPostWaveFlags(flags []FrameFlags, f0 []float64, sampleRate int, wave []float64) {
	if len(flags) == 0 || len(wave) == 0 || sampleRate <= 0 {
		return
	}
	hasGrowl := false
	maxComp := 0.0
	for _, fl := range flags {
		if fl[FlagGrowl] > 0 {
			hasGrowl = true
		}
		if fl[FlagPeakCompressor] > maxComp {
			maxComp = fl[FlagPeakCompressor]
		}
	}
	if !hasGrowl && maxComp <= 0 {
		return
	}

	frameSamples := float64(sampleRate) * FramePeriodMS * 0.001
	if hasGrowl && frameSamples > 0 {
		invSR := 1.0 / float64(sampleRate)
		for i := range wave {
			frame := int(float64(i) / frameSamples)
			if frame < len(f0) && f0[frame] < 50 {
				continue
			}
			fl := flags[min(frame, len(flags)-1)]
			if fl[FlagGrowl] <= 0 {
				continue
			}
			g := clampFlag(fl[FlagGrowl], 0, 100) * 0.01
			t := float64(i) * invSR
			// 34Hz付近のサブハーモニック振幅変調＋穏やかなソフトクリップでグロウル感を足す。
			mod := 1.0 - 0.38*g*(0.5-0.5*math.Cos(2*math.Pi*34.0*t))
			sample := wave[i] * mod
			drive := 1.0 + 1.4*g
			saturated := math.Tanh(sample*drive) / math.Tanh(drive)
			wave[i] = sample*(1-0.55*g) + saturated*(0.55*g)
		}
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

// computePhraseEndRampは休止（80ms以上の無声）直前や発話末尾の有声区間終端に0..1のランプを作る。
func computePhraseEndRamp(f0 []float64) []float64 {
	n := len(f0)
	ramp := make([]float64, n)
	const (
		minPauseFrames = 8  // 80ms
		maxTailFrames  = 18 // 180ms
	)
	for i := 0; i < n; {
		if !(f0[i] >= 50) {
			i++
			continue
		}
		start := i
		for i < n && f0[i] >= 50 {
			i++
		}
		end := i // [start, end) が有声区間
		silentAfter := 0
		for j := end; j < n && !(f0[j] >= 50); j++ {
			silentAfter++
		}
		if end == n || silentAfter >= minPauseFrames {
			span := end - start
			tail := min(maxTailFrames, max(1, span/2))
			tailStart := end - tail
			for f := tailStart; f < end; f++ {
				u := float64(f-tailStart+1) / float64(tail)
				ramp[f] = math.Pow(u, 1.5)
			}
		}
	}
	return ramp
}

// pitchJitterCentsは非整数比の3つの低周波正弦波を重ねた再現可能な滑らか揺らぎを返す。
func pitchJitterCents(tSec, amount float64) float64 {
	v := clampFlag(amount, 0, 100) * 0.01
	wave := 0.50*math.Sin(2*math.Pi*3.7*tSec+0.4) +
		0.33*math.Sin(2*math.Pi*6.3*tSec+1.9) +
		0.17*math.Sin(2*math.Pi*11.1*tSec+3.1)
	return v * 45.0 * wave
}

func deterministicRipple(seed int) float64 {
	// 再現可能な[-1, +1]の擬似乱数。
	x := uint64(seed)*6364136223846793005 + 1442695040888963407
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return float64(int64(x>>11))/float64(1<<52) - 1.0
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

// applyMouthFlagは第1ホルマント付近（250Hz〜1800Hz）のみを局所ワープする。
// 2500Hz以上の高次ホルマントは固定し、音源固有の声質を保つ。
func applyMouthFlag(sp, scratch []float64, width int, binHz, nyquist, mouth float64) {
	v := clampFlag(mouth, -100, 100) * 0.01
	if v == 0 || width < 2 {
		return
	}
	copy(scratch, sp)
	maxPos := float64(width - 1)
	const maxLogShift = 0.32
	prevSrc := 0.0
	for i := 0; i < width; i++ {
		hz := float64(i) * binHz
		weight := mouthBandWeight(hz)
		srcHz := hz
		if weight > 0 {
			srcHz = hz * math.Pow(2, -v*maxLogShift*weight)
		}
		if srcHz < prevSrc {
			srcHz = prevSrc
		}
		if srcHz > nyquist {
			srcHz = nyquist
		}
		prevSrc = srcHz
		pos := math.Min(srcHz/binHz, maxPos)
		i1 := min(int(math.Floor(pos)), width-2)
		t := pos - float64(i1)
		sp[i] = scratch[i1]*(1-t) + scratch[i1+1]*t
	}
}

func mouthBandWeight(hz float64) float64 {
	const (
		loStart = 150.0
		loFull  = 350.0
		hiFull  = 1500.0
		hiEnd   = 2500.0
	)
	if hz <= loStart || hz >= hiEnd {
		return 0
	}
	if hz < loFull {
		t := (hz - loStart) / (loFull - loStart)
		return 0.5 - 0.5*math.Cos(math.Pi*t)
	}
	if hz > hiFull {
		t := (hz - hiFull) / (hiEnd - hiFull)
		return 0.5 + 0.5*math.Cos(math.Pi*t)
	}
	return 1
}

// applyFormantEmphasisFlagはMoresamplerのMEフラグ相当。
// 対数スペクトル包絡を大域傾斜とフォルマント凹凸へ分け、凹凸コントラストを強弱する。
func applyFormantEmphasisFlag(sp, logSp, prefix []float64, width int, binHz, emphasis float64) {
	v := clampFlag(emphasis, -100, 100) * 0.01
	if v == 0 || width < 4 || binHz <= 0 {
		return
	}
	prefix[0] = 0
	for i := 0; i < width; i++ {
		lg := math.Log(math.Max(sp[i], 1e-12))
		logSp[i] = lg
		prefix[i+1] = prefix[i] + lg
	}
	halfWin := max(2, int(math.Round(450.0/binHz)))
	scale := 1.0 + 0.55*v
	beforePower, afterPower := 0.0, 0.0
	for i := 0; i < width; i++ {
		lo := max(0, i-halfWin)
		hi := min(width, i+halfWin+1)
		smooth := (prefix[hi] - prefix[lo]) / float64(hi-lo)
		detail := logSp[i] - smooth
		// 超高域のノイズ強調を避けるため7.5kHz以上は緩やかに弱める。
		hz := float64(i) * binHz
		bandScale := scale
		if hz > 7500 {
			t := clampFlag((hz-7500)/3000.0, 0, 1)
			bandScale = scale*(1-t) + 1.0*t
		}
		updated := math.Exp(smooth + detail*bandScale)
		if hz >= 100 && hz <= 6000 {
			beforePower += sp[i]
			afterPower += updated
		}
		sp[i] = updated
	}
	if beforePower > 0 && afterPower > 0 {
		norm := clampFlag(beforePower/afterPower, 0.35, 2.8)
		for i := 0; i < width; i++ {
			sp[i] *= norm
		}
	}
}

// applyResonanceFlagはMoresamplerのMrフラグ相当（3kHz付近のシンガーフォルマント増減）。
func applyResonanceFlag(sp []float64, width int, binHz, resonance float64) {
	v := clampFlag(resonance, -100, 100) * 0.01
	if v == 0 || width < 2 || binHz <= 0 {
		return
	}
	const (
		centerHz = 3000.0
		sigmaHz  = 480.0
		maxDB    = 8.5
	)
	for i := 0; i < width; i++ {
		hz := float64(i) * binHz
		d := (hz - centerHz) / sigmaHz
		if d*d > 16 {
			continue
		}
		db := v * maxDB * math.Exp(-0.5*d*d)
		sp[i] *= math.Pow(10, db/10.0)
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

// applySoftnessFlagはUTAU標準のCフラグ（0..100）相当の超高域金属感・ノイズ軽減。
func applySoftnessFlag(sp []float64, width int, binHz, softness float64) {
	v := clampFlag(softness, 0, 100) * 0.01
	if v <= 0 {
		return
	}
	// C=1で約13kHz、C=100で約6.5kHzから滑らかに減衰し、母音の明瞭さを保ったまま柔らかさを出す。
	cutoffHz := 13000.0 * math.Pow(6500.0/13000.0, v)
	for i := 0; i < width; i++ {
		hz := float64(i) * binHz
		if hz <= cutoffHz*0.5 {
			continue
		}
		ratio := hz / cutoffHz
		sp[i] /= 1.0 + math.Pow(ratio, 3.0)*v
	}
}

// applyConsonantGainFlagはMoresamplerのbフラグ（-20..+100）相当の無声子音増減。
// 増加側は母音より突出して全体音量を押し下げないよう緩やかに上限（約+5dB）へ収める。
func applyConsonantGainFlag(sp []float64, width int, consonantGain float64) {
	b := clampFlag(consonantGain, -20, 100)
	var amp float64
	if b < 0 {
		amp = clampFlag(1.0+b*0.05, 0.02, 1.0)
	} else {
		amp = 1.0 + 0.85*(1.0-math.Exp(-b/45.0))
	}
	powerGain := amp * amp
	for i := 0; i < width; i++ {
		sp[i] *= powerGain
	}
}

// applyPitchAmplitudeFlagはUTAU/MoresamplerのAフラグ（-100..+100）相当のピッチ連動音量。
// A>0は高音ほど控えめ、A<0は高音ほど力強くする。
func applyPitchAmplitudeFlag(sp []float64, width int, f0, refF0, pitchAmp float64) {
	v := clampFlag(pitchAmp, -100, 100) * 0.01
	if v == 0 || f0 < 50 || refF0 < 50 {
		return
	}
	semitones := 12.0 * math.Log2(f0/refF0)
	db := clampFlag(-v*semitones*0.8, -8.0, 8.0)
	gain := math.Pow(10, db/10.0)
	for i := 0; i < width; i++ {
		sp[i] *= gain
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

// applyVoicingReductionFlagはOpenUtau VOIC（VO/Hv/v）相当のささやき化。
// reduction=100（VO0）で非周期性を1.0へ寄せ、低域の唸りを抑えて自然なウィスパー声にする。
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

// isWhisperDuringは、startMSからdurationMSの間のどこかでささやき化（VO < 50）が掛かるかを返す。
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

func clampFlag(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
