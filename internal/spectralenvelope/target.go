package spectralenvelope

import "math"

type Manner int

const (
	Vowel Manner = iota + 1
	Nasal
	Approximant
	Fricative
	Stop
	Affricate
	Recorded
)

type Phone struct {
	StartMS, EndMS float64
	Manner         Manner
	Voiced         bool
	Open           bool
	Loudness       float64
}

type Target struct {
	Track       Track
	Phones      []Phone
	Approximate bool
}

func (t Track) span(startMS, endMS float64) (first, last int) {
	return max(0, int(math.Round(startMS/t.FrameMS))), min(t.Frames(), int(math.Round(endMS/t.FrameMS)))
}

func (t Track) phoneAt(phones []Phone) []Phone {
	result := make([]Phone, t.Frames())
	for _, phone := range phones {
		first, last := t.span(phone.StartMS, phone.EndMS)
		for frame := first; frame < last; frame++ {
			result[frame] = phone
		}
	}
	return result
}
