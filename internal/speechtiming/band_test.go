package speechtiming

import (
	"math"
	"math/rand"
	"testing"
)

func TestBandDistance(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for _, label := range []string{"a", "u", "n", "cl", "sh", "t", "sil"} {
		for range 100 {
			row := make([]float64, 80)
			p, q := bandLevels(label)
			var expected float64
			for i := range row {
				row[i] = r.NormFloat64()
				v := p
				if i >= 45 {
					v = q
				}
				d := row[i] - 1.25*v
				expected += d * d
			}
			a, b := bandRows(row, label)
			var got float64
			for i := range a {
				d := a[i] - b[i]
				got += d * d
			}
			if math.Abs(got-expected) > 1e-9 {
				t.Fatal(got, expected)
			}
		}
	}
}

func TestBandMap(t *testing.T) {
	r := rand.New(rand.NewSource(43))
	for range 150 {
		n := r.Intn(310) + 2
		f := Features{Frames: n, FFTSize: 128, SampleRate: 44100, Spectrum: make([]float64, n*65)}
		for i := range f.Spectrum {
			f.Spectrum[i] = math.Exp(r.NormFloat64() * 3)
		}
		tl := Timeline{}
		fixed := map[int]bool{0: true, n - 1: true}
		for i := r.Intn(5); i < n; {
			tl.Starts = append(tl.Starts, float64(i)/100)
			fixed[i] = true
			fixed[i-1] = true
			k := min(n, i+r.Intn(38)+1)
			tl.Spans = append(tl.Spans, Span{Start: float64(i) / 100, End: float64(k) / 100, Label: []string{"a", "s", "cl", "sil", "n", "k"}[r.Intn(6)]})
			i = k
		}
		tl.Ends = []float64{float64(n-1) / 100}
		fixed[n-2] = true
		pos := bandMap(tl, f)
		w := protectPhraseEnds(n, tl.Starts, tl.Ends)
		for i, v := range pos {
			if math.IsNaN(v) || v < 0 || v > float64(n-1) || (fixed[i] || w[i] == 0) && v != float64(i) || i > 0 && (v-pos[i-1] < .499999 || v-pos[i-1] > 2.000001) {
				t.Fatalf("frame %d: position %g, fixed=%v, weight=%g", i, v, fixed[i], w[i])
			}
		}
	}
}

func TestProtectShortVowels(t *testing.T) {
	for _, tc := range []struct {
		label string
		want  float64
	}{{"sh", 0}, {"s", .25}, {"k", 1}} {
		w := make([]float64, 15)
		for i := range w {
			w[i] = 1
		}
		protectShortVowels(w, []Span{{Label: "a", Start: .01, End: .03}, {Label: tc.label, Start: .03, End: .13}})
		for i, v := range w {
			want := tc.want
			if i < 1 || i >= 13 {
				want = 1
			}
			if v != want {
				t.Fatalf("%s frame %d: got %g, want %g", tc.label, i, v, want)
			}
		}
	}
}
