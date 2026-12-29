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
	difference := Difference(output, Target{Track: target})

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

func TestApplyStopsAtTheShortestInput(t *testing.T) {
	const fftSize, bins = 8, 5
	spectrum, difference := make([]float64, 2*bins), make([]float64, 2*Bands)
	for i := range spectrum {
		spectrum[i] = 1
	}
	for i := range difference {
		difference[i] = 10 * perDB
	}
	Apply(spectrum, make([]float64, bins), []float64{200}, difference, fftSize, 44100)
	if spectrum[1] < 9 || spectrum[bins+1] != 1 {
		t.Fatalf("power = %.2f, %.2f, want about 10 and 1", spectrum[1], spectrum[bins+1])
	}
}

func TestDifferenceLeavesTheVoice(t *testing.T) {
	output := vowel(900, -60)
	if got := largest(Difference(output, Target{Track: vowel(900, -20)})); got > 0.01 {
		t.Fatalf("the same envelope changed the voice by %.2f", got)
	}
	unvoiced := vowel(1300, -20)
	clear(unvoiced.Voiced)
	if got := largest(Difference(output, Target{Track: unvoiced})); got != 0 {
		t.Fatalf("an unvoiced target changed the voice by %.2f", got)
	}
}

func TestShapeConsonants(t *testing.T) {
	recorded := newTrack(20, 10)
	for frame := range recorded.LevelDB {
		recorded.LevelDB[frame] = -30
	}
	shape := func(manner Manner, levels ...float64) []float64 {
		target := newTrack(20, 10)
		copy(target.LevelDB, levels)
		shapeConsonants(target, recorded, 0, []Phone{{EndMS: float64(len(levels)) * 10, Manner: manner}})
		return target.LevelDB[:len(levels)]
	}

	for frame, level := range shape(Fricative, -2, -8, -20, -20, -20, -20, -20, -20, -8, -2) {
		if level > -20+voicelessEdgeDB+1e-9 {
			t.Fatalf("fricative frame %d is %.1f dB, want at most %.1f dB above the middle", frame, level, voicelessEdgeDB)
		}
	}
	levels := shape(Affricate, -5, -10, -20, -30, -10, -5, -8, -12)
	if levels[0] != -30 || levels[3] != -45 || levels[5] != -5 {
		t.Fatalf("affricate = %.1f, want the closing no louder than the recording and a deeper closure", levels)
	}
}
