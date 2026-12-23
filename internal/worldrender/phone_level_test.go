package worldrender

import (
	"math"
	"testing"
)

func TestLevelPhonesKeepsUserVolume(t *testing.T) {
	const rate = 16000
	level := func(wave []float64, startMS, endMS int) float64 {
		sum := 0.0
		for _, v := range wave[startMS*rate/1000 : endMS*rate/1000] {
			sum += v * v
		}
		return 10 * math.Log10(sum/float64((endMS-startMS)*rate/1000))
	}
	render := func(volume float64) []float64 {
		wave := make([]float64, rate*3/10)
		phones := []PhoneLevel{
			{StartMS: 0, EndMS: 100, Volume: 1, Vowel: true, Sonorant: true},
			{StartMS: 100, EndMS: 200, LevelDB: -2, Volume: volume, Sonorant: true},
			{StartMS: 200, EndMS: 300, Volume: 1, Vowel: true, Sonorant: true},
		}
		for i := range wave {
			amplitude := 0.4
			if phone := i * 10 / rate; phone == 1 {
				amplitude = 0.1 * volume
			}
			wave[i] = amplitude * math.Sin(2*math.Pi*400*float64(i)/rate)
		}
		levelPhones(wave, rate, phones)
		return wave
	}
	plain, edited := render(1), render(0.5)
	if got := level(plain, 130, 170) - level(plain, 30, 70); math.Abs(got+4) > 0.5 {
		t.Fatalf("quiet phone is %.1f dB from the vowel, want about -4", got)
	}
	if got := level(edited, 130, 170) - level(plain, 130, 170); math.Abs(got+6) > 0.2 {
		t.Fatalf("halving the volume changed the phone by %.1f dB, want -6", got)
	}
	if got := level(edited, 30, 70) - level(plain, 30, 70); math.Abs(got) > 0.1 {
		t.Fatalf("editing one phone changed another by %.1f dB", got)
	}
}
