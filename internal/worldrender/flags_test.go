package worldrender

import (
	"math"
	"reflect"
	"testing"
)

func makeFlags(id FlagID, val float64) FrameFlags {
	var f FrameFlags
	f[id] = val
	return f
}

func makeSyntheticFeatures(sampleRate, fftSize, frames int, f0Hz float64) worldFeatures {
	width := fftSize/2 + 1
	nyquist := float64(sampleRate) * 0.5
	binHz := nyquist / float64(width-1)
	f0 := make([]float64, frames)
	sp := make([]float64, frames*width)
	ap := make([]float64, frames*width)
	for frame := 0; frame < frames; frame++ {
		f0[frame] = f0Hz
		for bin := 0; bin < width; bin++ {
			hz := float64(bin) * binHz
			val := 0.05 +
				math.Exp(-math.Pow((hz-700)/160, 2)) +
				0.6*math.Exp(-math.Pow((hz-1800)/240, 2)) +
				0.3*math.Exp(-math.Pow((hz-3200)/320, 2))
			sp[frame*width+bin] = val
			ap[frame*width+bin] = 0.05 + 0.2*(hz/nyquist)
		}
	}
	return worldFeatures{Frames: frames, FFTSize: fftSize, F0: f0, Spectrum: sp, Aperiodicity: ap, FramePeriodMS: FramePeriodMS}
}

func TestComputePhraseEndRampSkipsNonFiniteF0(t *testing.T) {
	ramp := computePhraseEndRamp([]float64{math.NaN(), 200, math.NaN()})
	if len(ramp) != 3 {
		t.Fatalf("ramp length = %d, want 3", len(ramp))
	}
}

func TestApplyWorldFlagsNeutralIsBitExact(t *testing.T) {
	orig := makeSyntheticFeatures(44100, 2048, 4, 220)
	got := makeSyntheticFeatures(44100, 2048, 4, 220)

	applyWorldFlags(nil, 44100, &got)
	if !reflect.DeepEqual(orig, got) {
		t.Fatal("nil flags mutated features")
	}
	applyWorldFlags([]FrameFlags{{}, {}, {}, {}}, 44100, &got)
	if !reflect.DeepEqual(orig, got) {
		t.Fatal("neutral flags mutated features")
	}
	wave := []float64{0.1, -0.2, 0.3}
	waveCopy := append([]float64(nil), wave...)
	applyWorldPostWaveFlags([]FrameFlags{{}}, orig.F0, 44100, wave)
	if !reflect.DeepEqual(wave, waveCopy) {
		t.Fatal("neutral post-wave flags mutated wave")
	}
}

func TestApplyWorldFlagsGenderShiftsFormants(t *testing.T) {
	sampleRate, fftSize := 44100, 2048
	width := fftSize/2 + 1
	binHz := float64(sampleRate) * 0.5 / float64(width-1)
	peakHz := func(sp []float64) float64 {
		bestBin := 0
		for i := 1; i < width; i++ {
			if sp[i] > sp[bestBin] {
				bestBin = i
			}
		}
		return float64(bestBin) * binHz
	}

	base := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	basePeak := peakHz(base.Spectrum)

	var fl FrameFlags
	fl[FlagGender] = 20
	deeper := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	applyWorldFlags([]FrameFlags{fl}, sampleRate, &deeper)
	if got := peakHz(deeper.Spectrum); !(got < basePeak) {
		t.Fatalf("g+20 peak = %.1fHz, want < %.1fHz", got, basePeak)
	}

	fl[FlagGender] = -20
	brighter := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	applyWorldFlags([]FrameFlags{fl}, sampleRate, &brighter)
	if got := peakHz(brighter.Spectrum); !(got > basePeak) {
		t.Fatalf("g-20 peak = %.1fHz, want > %.1fHz", got, basePeak)
	}
}

func TestApplyWorldFlagsBreathinessPreservesLowBandAP(t *testing.T) {
	sampleRate, fftSize := 44100, 2048
	width := fftSize/2 + 1
	binHz := float64(sampleRate) * 0.5 / float64(width-1)

	orig := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	breathy := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	var fl FrameFlags
	fl[FlagBreathiness] = 80
	applyWorldFlags([]FrameFlags{fl}, sampleRate, &breathy)

	for bin := 0; bin < width; bin++ {
		hz := float64(bin) * binHz
		if hz <= 1000 && breathy.Aperiodicity[bin] != orig.Aperiodicity[bin] {
			t.Fatalf("low-band ap changed at %.1fHz: %v -> %v", hz, orig.Aperiodicity[bin], breathy.Aperiodicity[bin])
		}
	}
	hiBin := int(math.Round(3500.0 / binHz))
	if !(breathy.Aperiodicity[hiBin] > orig.Aperiodicity[hiBin]+0.1) {
		t.Fatalf("high-band ap did not increase: %v -> %v", orig.Aperiodicity[hiBin], breathy.Aperiodicity[hiBin])
	}
}

func TestApplyWorldFlagsMouthPreservesHighFormant(t *testing.T) {
	sampleRate, fftSize := 44100, 2048
	width := fftSize/2 + 1
	binHz := float64(sampleRate) * 0.5 / float64(width-1)

	orig := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	open := makeSyntheticFeatures(sampleRate, fftSize, 1, 220)
	var fl FrameFlags
	fl[FlagMouth] = 80
	applyWorldFlags([]FrameFlags{fl}, sampleRate, &open)

	hiBin := int(math.Round(3200.0 / binHz))
	if math.Abs(open.Spectrum[hiBin]-orig.Spectrum[hiBin]) > 1e-9 {
		t.Fatalf("high-band spectrum changed under Mo: %v -> %v", orig.Spectrum[hiBin], open.Spectrum[hiBin])
	}
}

func TestApplyWorldFlagsExtendedSuite(t *testing.T) {
	const (
		sr      = 44100
		fftSize = 2048
	)
	width := fftSize/2 + 1
	binHz := float64(sr) * 0.5 / float64(width-1)

	shifted := makeSyntheticFeatures(sr, fftSize, 2, 220)
	applyWorldFlags([]FrameFlags{makeFlags(FlagPitchShiftCents, 1200)}, sr, &shifted)
	if math.Abs(shifted.F0[0]-440.0) > 0.1 {
		t.Fatalf("t+1200 F0 = %.2f, want 440", shifted.F0[0])
	}

	robot := makeSyntheticFeatures(sr, fftSize, 3, 220)
	robot.F0 = []float64{180, 220, 280}
	applyWorldFlags([]FrameFlags{makeFlags(FlagRobot, 100)}, sr, &robot)
	for i, f := range robot.F0 {
		if math.Abs(f-220.0) > 1e-6 {
			t.Fatalf("W100 F0[%d] = %.2f, want 220", i, f)
		}
	}

	whisper := makeSyntheticFeatures(sr, fftSize, 1, 220)
	applyWorldFlags([]FrameFlags{makeFlags(FlagVoicingReduction, 100)}, sr, &whisper)
	for bin := 0; bin < width; bin++ {
		if whisper.Aperiodicity[bin] < 0.999 {
			t.Fatalf("VO0 AP[%d] = %v, want ~1.0", bin, whisper.Aperiodicity[bin])
		}
	}

	orig := makeSyntheticFeatures(sr, fftSize, 1, 220)
	res := makeSyntheticFeatures(sr, fftSize, 1, 220)
	applyWorldFlags([]FrameFlags{makeFlags(FlagResonance, 100)}, sr, &res)
	bin3k := int(math.Round(3000.0 / binHz))
	if !(res.Spectrum[bin3k] > orig.Spectrum[bin3k]*3.0) {
		t.Fatalf("Mr+100 did not boost 3kHz: %v -> %v", orig.Spectrum[bin3k], res.Spectrum[bin3k])
	}

	cons := makeSyntheticFeatures(sr, fftSize, 2, 220)
	cons.F0[0] = 0
	beforeUnvoiced := cons.Spectrum[10]
	beforeVoiced := cons.Spectrum[width+10]
	applyWorldFlags([]FrameFlags{makeFlags(FlagConsonantGain, 20)}, sr, &cons)
	if !(cons.Spectrum[10] > beforeUnvoiced*1.5) {
		t.Fatalf("b+20 did not boost unvoiced frame: %v -> %v", beforeUnvoiced, cons.Spectrum[10])
	}
	if cons.Spectrum[width+10] != beforeVoiced {
		t.Fatalf("b+20 mutated voiced frame: %v -> %v", beforeVoiced, cons.Spectrum[width+10])
	}

	eb := makeSyntheticFeatures(sr, fftSize, 20, 220)
	hiBin := int(math.Round(3500.0 / binHz))
	origAP := eb.Aperiodicity[hiBin]
	applyWorldFlags([]FrameFlags{makeFlags(FlagEndBreathiness, 100)}, sr, &eb)
	if eb.Aperiodicity[hiBin] != origAP {
		t.Fatalf("eb modified start of phrase: %v -> %v", origAP, eb.Aperiodicity[hiBin])
	}
	if !(eb.Aperiodicity[19*width+hiBin] > origAP+0.2) {
		t.Fatalf("eb did not increase tail AP: %v -> %v", origAP, eb.Aperiodicity[19*width+hiBin])
	}

	all := makeSyntheticFeatures(sr, fftSize, 12, 220)
	all.F0[3] = 280
	all.F0[7] = 170
	var combo FrameFlags
	combo[FlagGender] = -8
	combo[FlagMouth] = 25
	combo[FlagTension] = 30
	combo[FlagFormantEmphasis] = 40
	combo[FlagResonance] = 35
	combo[FlagLowpass] = 20
	combo[FlagSoftness] = 40
	combo[FlagBreathiness] = 30
	combo[FlagPitchJitter] = 50
	combo[FlagGrowl] = 60
	combo[FlagCoarseness] = 40
	combo[FlagPitchAmplitude] = -50
	combo[FlagPeakCompressor] = 86
	applyWorldFlags([]FrameFlags{combo}, sr, &all)
	for i, v := range all.Spectrum {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			t.Fatalf("invalid spectrum[%d] = %v", i, v)
		}
	}
	for i, v := range all.Aperiodicity {
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
			t.Fatalf("invalid aperiodicity[%d] = %v", i, v)
		}
	}
	wave := make([]float64, sr/2)
	for i := range wave {
		amp := 0.08
		if i > len(wave)/2 {
			amp = 0.65
		}
		wave[i] = amp * math.Sin(2*math.Pi*220*float64(i)/sr)
	}
	applyWorldPostWaveFlags([]FrameFlags{combo}, all.F0, sr, wave)
	for i, v := range wave {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1.0 {
			t.Fatalf("invalid post-wave sample[%d] = %v", i, v)
		}
	}
}
