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
	applyWorldPostWaveFlags([]FrameFlags{{}}, 44100, wave)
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

func TestApplyWorldFlagsPitchShiftAndCombination(t *testing.T) {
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
			t.Fatalf("W F0[%d] = %.2f, want 220", i, f)
		}
	}

	whisper := makeSyntheticFeatures(sr, fftSize, 1, 220)
	applyWorldFlags([]FrameFlags{makeFlags(FlagVoicingReduction, 100)}, sr, &whisper)
	for bin := 0; bin < width; bin++ {
		if whisper.Aperiodicity[bin] < 0.999 {
			t.Fatalf("Mv0 AP[%d] = %v, want ~1.0", bin, whisper.Aperiodicity[bin])
		}
	}

	orig := makeSyntheticFeatures(sr, fftSize, 1, 220)
	highpass := makeSyntheticFeatures(sr, fftSize, 1, 220)
	applyWorldFlags([]FrameFlags{makeFlags(FlagHighpass, 99)}, sr, &highpass)
	lowBin := int(math.Round(200.0 / binHz))
	highBin := int(math.Round(5000.0 / binHz))
	if !(highpass.Spectrum[lowBin] < orig.Spectrum[lowBin]*0.1) || highpass.Spectrum[highBin] < orig.Spectrum[highBin]*0.99 {
		t.Fatalf("h99 200Hz %v -> %v, 5kHz %v -> %v", orig.Spectrum[lowBin], highpass.Spectrum[lowBin],
			orig.Spectrum[highBin], highpass.Spectrum[highBin])
	}

	vowel := makeSyntheticFeatures(sr, fftSize, 2, 220)
	vowel.F0[1] = 0
	applyWorldFlags([]FrameFlags{makeFlags(FlagVowelBreathReduction, 100)}, sr, &vowel)
	if !(vowel.Aperiodicity[highBin] < orig.Aperiodicity[highBin]*0.2) {
		t.Fatalf("Y0 voiced AP %v -> %v", orig.Aperiodicity[highBin], vowel.Aperiodicity[highBin])
	}
	if vowel.Aperiodicity[width+highBin] != orig.Aperiodicity[highBin] {
		t.Fatalf("Y0 changed unvoiced AP %v -> %v", orig.Aperiodicity[highBin], vowel.Aperiodicity[width+highBin])
	}

	all := makeSyntheticFeatures(sr, fftSize, 12, 220)
	all.F0[3] = 280
	all.F0[7] = 170
	var combo FrameFlags
	combo[FlagGender] = -8
	combo[FlagTension] = 30
	combo[FlagLowpass] = 20
	combo[FlagHighpass] = 30
	combo[FlagBreathiness] = 30
	combo[FlagVowelBreathReduction] = 40
	combo[FlagVoicingReduction] = 20
	combo[FlagRobot] = 50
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
	applyWorldPostWaveFlags([]FrameFlags{combo}, sr, wave)
	for i, v := range wave {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1.0 {
			t.Fatalf("invalid post-wave sample[%d] = %v", i, v)
		}
	}
}
