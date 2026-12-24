package spectralenvelope

import (
	"math"
	"testing"
)

const testFrames = 60

func vowel(hz, floorDB float64) Track {
	track := newTrack(testFrames, 10)
	for frame := range testFrames {
		row := track.Row(frame)
		for band, at := range bandHz() {
			distance := math.Log2((at + 100) / (hz + 100))
			row[band] = (floorDB + 12*math.Exp(-8*distance*distance)) * perDB
		}
		track.LevelDB[frame] = levelDB(row)
		track.Voiced[frame] = true
	}
	return track
}

func peakHz(row []float64) float64 {
	best := 0
	for band, v := range row {
		if v > row[best] {
			best = band
		}
	}
	return bandHz()[best]
}

func largest(values []float64) float64 {
	result := 0.0
	for _, v := range values {
		result = max(result, math.Abs(v))
	}
	return result
}

func TestDifferenceMovesResonance(t *testing.T) {
	output, target := vowel(900, -60), vowel(1300, -20)
	difference := Difference(output, target, []Span{{StartMS: 0, EndMS: 200}})

	if got := largest(difference[:15*Bands]); got != 0 {
		t.Fatalf("the kept span changed by %.2f", got)
	}
	const frame = 45
	changed := make([]float64, Bands)
	for band, v := range output.Row(frame) {
		changed[band] = v + difference[frame*Bands+band]
	}
	if before, after := peakHz(output.Row(frame)), peakHz(changed); before > 1000 || after < 1150 {
		t.Fatalf("resonance moved from %.0f Hz to %.0f Hz, want about 1300 Hz", before, after)
	}
	if got := levelDB(changed) - levelDB(output.Row(frame)); math.Abs(got) > 0.5 {
		t.Fatalf("level changed by %.1f dB", got)
	}
}

func TestApplyKeepsNoiseBetweenHarmonics(t *testing.T) {
	const fftSize, bins = 8, 5
	spectrum, noise := make([]float64, 2*bins), make([]float64, 2*bins)
	for i := range spectrum {
		spectrum[i], noise[i] = 1, 0.1
	}
	difference := make([]float64, 2*Bands)
	for i := range difference {
		difference[i] = 10 * perDB
	}
	Apply(spectrum, noise, []float64{200, 0}, difference, fftSize, 44100)
	voiced, unvoiced := spectrum[1]*noise[1]*noise[1], spectrum[bins+1]*noise[bins+1]*noise[bins+1]
	if spectrum[1] < 9 || voiced > 0.011 {
		t.Fatalf("voiced frame: power %.2f, noise %.4f, want about 10 and 0.01", spectrum[1], voiced)
	}
	if math.Abs(unvoiced-0.1) > 1e-6 {
		t.Fatalf("unvoiced frame: noise %.4f, want 0.1", unvoiced)
	}
}

func TestDifferenceLeavesTheVoice(t *testing.T) {
	output := vowel(900, -60)
	if got := largest(Difference(output, vowel(900, -20), nil)); got > 0.01 {
		t.Fatalf("the same envelope changed the voice by %.2f", got)
	}
	unvoiced := vowel(1300, -20)
	clear(unvoiced.Voiced)
	if got := largest(Difference(output, unvoiced, nil)); got != 0 {
		t.Fatalf("an unvoiced target changed the voice by %.2f", got)
	}
}

func TestApplyHandlesTruncatedSlicesAndInvalidParams(t *testing.T) {
	const fftSize, bins = 8, 5
	spectrum := make([]float64, 3*bins)
	noise := make([]float64, 1*bins)
	f0 := []float64{200}
	diff := make([]float64, 3*Bands)
	for i := range spectrum {
		spectrum[i] = 1
	}
	for i := range noise {
		noise[i] = 0.2
	}
	for i := range diff {
		diff[i] = 5 * perDB
	}
	Apply(spectrum, noise, f0, diff, fftSize, 44100)
	Apply(spectrum, noise, nil, diff, fftSize, 44100)
	Apply(spectrum, nil, f0, diff, fftSize, 44100)
	Apply(spectrum, noise, f0, diff, 0, 44100)
	Apply(spectrum, noise, f0, diff, -4, 44100)
	Apply(spectrum, noise, f0, diff, fftSize, 0)
}

func BenchmarkDifference(b *testing.B) {
	output, target := vowel(900, -60), vowel(1300, -20)
	keep := []Span{{StartMS: 0, EndMS: 200}}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = Difference(output, target, keep)
	}
}
