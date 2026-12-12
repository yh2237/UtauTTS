package worldrender

import (
	"math"
	"testing"
)

func panTestUnit(duration float64) preparedWorldUnit {
	frames := int(duration/worldFramePeriodMS) + 1
	features := worldFeatures{Frames: frames, FFTSize: 2,
		F0: make([]float64, frames), Spectrum: make([]float64, frames*2), Aperiodicity: make([]float64, frames*2)}
	for frame := range frames {
		features.F0[frame] = 200
		features.Spectrum[frame*2], features.Spectrum[frame*2+1] = 1, 1
	}
	return preparedWorldUnit{cached: cachedWorldUnit{duration: duration, features: features}}
}

func TestWorldMixPanGains(t *testing.T) {
	far := 1 / math.Sqrt2
	for _, tc := range []struct {
		name        string
		units       []Unit
		left, right []float64
	}{
		{
			name: "separate units keep their own side and fill the gap",
			units: []Unit{
				{LengthMS: 10, RequiredLengthMS: 10, Pan: -100},
				{PositionMS: 20, LengthMS: 10, RequiredLengthMS: 10, Pan: 100},
			},
			left:  []float64{1, 1, 0, 0, 0},
			right: []float64{0, 0, 1, 1, 1},
		},
		{
			name: "overlapping units share power",
			units: []Unit{
				{LengthMS: 40, RequiredLengthMS: 40, Pan: -100},
				{LengthMS: 40, RequiredLengthMS: 40, Pan: 100},
			},
			left:  []float64{far, far, far, far, far},
			right: []float64{far, far, far, far, far},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := phraseInput{F0Curve: []float64{200, 200, 200, 200, 200}, Units: tc.units}
			prepared := make([]preparedWorldUnit, len(tc.units))
			for index, item := range tc.units {
				prepared[index] = panTestUnit(item.LengthMS)
			}
			got := mixWorldFeatures(input, prepared, 2, 1)
			for _, field := range []struct {
				name      string
				got, want []float64
			}{{"left", got.LeftGain, tc.left}, {"right", got.RightGain, tc.right}} {
				if len(field.got) != len(field.want) {
					t.Fatalf("%s length = %d, want %d", field.name, len(field.got), len(field.want))
				}
				for i, want := range field.want {
					if math.Abs(field.got[i]-want) > 1e-9 {
						t.Errorf("%s[%d] = %g, want %g", field.name, i, field.got[i], want)
					}
				}
			}
		})
	}
}

func TestWorldMixWithoutPanStaysMono(t *testing.T) {
	input := phraseInput{F0Curve: []float64{200, 200}, Units: []Unit{{LengthMS: 10, RequiredLengthMS: 10}}}
	got := mixWorldFeatures(input, []preparedWorldUnit{panTestUnit(10)}, 2, 1)
	if got.LeftGain != nil || got.RightGain != nil {
		t.Fatal("unpanned mix produced channel gains")
	}
}

func TestFillWorldPanGapsUsesNearestFrame(t *testing.T) {
	nan := math.NaN()
	gains := []float64{nan, .2, nan, nan, nan, .8, nan}
	fillWorldPanGaps(gains)
	want := []float64{.2, .2, .2, .8, .8, .8, .8}
	for i := range want {
		if gains[i] != want[i] {
			t.Fatalf("gains = %v, want %v", gains, want)
		}
	}
	empty := []float64{nan, nan}
	fillWorldPanGaps(empty)
	if empty[0] != 1 || empty[1] != 1 {
		t.Fatalf("empty gains = %v, want centered", empty)
	}
}

func TestWorldOutputInterleavesChannels(t *testing.T) {
	wave := make([]float64, 30)
	for i := range wave {
		wave[i] = .5
	}
	pipeline := &worldPhrasePipeline{input: phraseInput{SampleRate: 1000}, wave: wave, features: worldFeatures{
		FramePeriodMS: 10, LeftGain: []float64{1, 1, 1, 1}, RightGain: []float64{0, 0, 0, 0},
	}}
	audio := pipeline.output()
	if audio.channels != 2 || len(audio.samples) != 2*len(wave) {
		t.Fatalf("output = %d channels, %d samples", audio.channels, len(audio.samples))
	}
	for i := range wave {
		if audio.samples[2*i] != .5 || audio.samples[2*i+1] != 0 {
			t.Fatalf("sample %d = %v/%v, want .5/0", i, audio.samples[2*i], audio.samples[2*i+1])
		}
	}
}
