package speechtiming

import "math"

const (
	timingMels = 80
	bandSplit  = 45
)

func bandLevels(label string) (float64, float64) {
	switch label {
	case "i", "u":
		return .25, .25
	case "N", "m", "n", "my", "ny":
		return .2, -.5
	case "sil", "cl":
		return -1.75, -1.75
	case "s", "sh", "z", "j", "ch", "ts", "h", "f", "hy":
		return -.7, 1
	case "k", "ky", "t", "ty", "p", "py", "b", "by", "d", "dy", "g", "gy":
		return -1.1, -1.1
	default:
		return .45, .35
	}
}

func bandRows(row []float64, label string) ([]float64, []float64) {
	const cut = bandSplit
	const scale = 1.25
	sum := func(xs []float64) float64 {
		var s float64
		for _, v := range xs {
			s += v
		}
		return s
	}
	a, b := math.Sqrt(cut), math.Sqrt(float64(len(row)-cut))
	x, y := sum(row[:cut])/a, sum(row[cut:])/b
	p, q := bandLevels(label)
	var power float64
	for _, v := range row {
		power += v * v
	}
	return []float64{x, y, math.Sqrt(max(0, power-x*x-y*y))}, []float64{p * a * scale, q * b * scale, 0}
}

func timingFrame(s float64) int { return int(math.Round(s * 1000 / FrameMS)) }

func bandMap(t Timeline, f Features) []float64 {
	n := f.Frames
	rows := logMel(f.Spectrum, n, f.FFTSize, f.SampleRate, timingMels)
	labels := make([]string, n)
	for i := range labels {
		labels[i] = "sil"
	}
	speech := make([]bool, n)
	for _, sp := range t.Spans {
		a := max(0, timingFrame(sp.Start))
		b := min(n, max(a+1, timingFrame(sp.End)))
		for i := a; i < b; i++ {
			labels[i] = sp.Label
		}
		if sp.Label != "sil" {
			for i := max(0, int(sp.Start*1000/FrameMS)); i < min(n, int(sp.End*1000/FrameMS)+1); i++ {
				speech[i] = true
			}
		}
	}
	normalize(rows, speech)
	source, target := make([][]float64, n), make([][]float64, n)
	for i, row := range rows {
		source[i], target[i] = bandRows(row, labels[i])
	}

	anchors := make([]float64, 0, len(t.Starts)+len(t.Ends))
	fixed := make([]bool, n)
	fixed[0], fixed[n-1] = true, true
	for _, list := range [][]float64{t.Starts, t.Ends} {
		for _, v := range list {
			k := timingFrame(v)
			if k > 0 && k < n {
				anchors = append(anchors, float64(k))
				fixed[k], fixed[k-1] = true, true
			}
		}
	}
	w := protectPhraseEnds(n, t.Starts, t.Ends)
	protectShortVowels(w, t.Spans)
	pos := warpMap(source, target, anchors, n)
	for i, v := range pos {
		if fixed[i] || w[i] == 0 {
			pos[i] = float64(i)
		} else {
			pos[i] = float64(i) + w[i]*(v-float64(i))
		}
	}
	limitStretch(pos)
	return pos
}

func limitStretch(pos []float64) {
	n := len(pos)
	for i := 1; i < n; i++ {
		pos[i] = min(pos[i], max(float64(i), pos[i-1]+maxStretch))
		pos[i] = max(pos[i], min(float64(i), pos[i-1]+1/maxStretch))
	}
	for i := n - 2; i >= 0; i-- {
		pos[i] = min(pos[i], pos[i+1]-1/maxStretch)
		pos[i] = max(pos[i], pos[i+1]-maxStretch)
	}
}

func protectShortVowels(w []float64, spans []Span) {
	for j, sp := range spans {
		if j == 0 || sp.Label != "sh" && sp.Label != "s" && sp.Label != "ts" && sp.Label != "ch" {
			continue
		}
		prev := spans[j-1]
		switch prev.Label {
		case "a", "i", "u", "e", "o":
		default:
			continue
		}
		a, b, c := max(0, timingFrame(prev.Start)), max(0, timingFrame(sp.Start)), min(len(w), timingFrame(sp.End))
		if a >= b || b >= c || c-b < 7 {
			continue
		}
		gain := min(1, 1.5*float64(b-a)/float64(c-a))
		if sp.Label == "sh" && c-b >= 10 && b-a <= (c-a)*2/5 {
			gain = 0
		}
		for i := a; i < c; i++ {
			w[i] *= gain
		}
	}
}
