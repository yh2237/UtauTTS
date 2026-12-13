package openutau

import (
	"math"
	"slices"
	"sort"
)

// Contourは、FrameMS間隔の音高（MIDIのノート番号×100、cent）。
type Contour struct {
	StartMS float64
	FrameMS float64
	Cents   []float64
}

func (c Contour) At(tMS float64) float64 {
	if c.FrameMS <= 0 || len(c.Cents) == 0 {
		return 0
	}
	position := (tMS - c.StartMS) / c.FrameMS
	left := int(math.Floor(position))
	if left < 0 {
		return c.Cents[0]
	}
	if left >= len(c.Cents)-1 {
		return c.Cents[len(c.Cents)-1]
	}
	progress := position - float64(left)
	return c.Cents[left]*(1-progress) + c.Cents[left+1]*progress
}

type Rendition struct {
	Phonemizer string
	Pitch      Contour
	Morae      []RenditionMora
}

// RenditionMoraのPreutterDeltaとOverlapDeltaは原音設定の値からの差（ms）。
type RenditionMora struct {
	StartMS       float64
	DurationMS    float64
	Volume        *float64
	PreutterDelta *float64
	OverlapDelta  *float64
}

// 以下はOpenUtauの「Bake Pitch」（OpenUtau.Core/Editing/NoteBatchEdits.cs）に合わせる。
// OpenUtauは音高を5tickごとに計算し、ピッチ点を許容10centで減らす。
const (
	bakeInterval = 5
	bakeEpsilon  = 10.0
)

type noteSpan struct {
	start, end int
}

type bakePoint struct {
	x     int
	y     float64
	shape string
}

type bakedNote struct {
	tone      int
	points    []bakePoint
	snapFirst bool
}

// 前のノートと接するノートは、前のノートの終わり近くで曲線が前のノートの高さを横切る所から点を持つ。
// OpenUtauはそこで前のノートの高さを基準に点を足すので、前のノートの点を高さ0で終えれば曲線が重ならない。
func bakeNotes(spans []noteSpan, ticksPerMS float64, centsAt func(tick float64) float64) []bakedNote {
	notes := make([]bakedNote, len(spans))
	for index, span := range spans {
		notes[index].tone = noteTone(span, ticksPerMS, centsAt)
	}
	starts := make([]int, len(spans))
	for index, span := range spans {
		starts[index] = span.start
	}
	// ノートの終わりは、モーラごとの値で段差のある曲線でも次のノートの値を拾わないように、半tick手前で測る。
	endValue := func(tick int) float64 { return centsAt(float64(tick) - 0.5) }
	handoffs := make([]int, len(spans))
	crossed := make([]bool, len(spans))
	for index, span := range spans {
		handoffs[index] = span.end
		if index+1 >= len(spans) || spans[index+1].start != span.end {
			continue
		}
		if tick, ok := lastCrossing(span, float64(notes[index].tone*100), centsAt, endValue); ok {
			handoffs[index] = tick
			crossed[index] = true
			starts[index+1] = tick
		}
	}
	for index, span := range spans {
		start, end := starts[index], handoffs[index]
		valueAt := func(tick int) float64 {
			switch {
			case tick == end && crossed[index]:
				return float64(notes[index].tone * 100)
			case tick == start && index > 0 && crossed[index-1]:
				return float64(notes[index-1].tone * 100)
			case tick == end:
				return endValue(tick)
			}
			return centsAt(float64(tick))
		}
		ticks := []int{start}
		for tick := start + bakeInterval; tick < end; tick += bakeInterval {
			ticks = append(ticks, tick)
		}
		if span.start > start && span.start < end && !slices.Contains(ticks, span.start) {
			ticks = append(ticks, span.start)
		}
		if end > start {
			ticks = append(ticks, end)
		}
		sort.Ints(ticks)
		samples := make([]bakePoint, len(ticks))
		for i, tick := range ticks {
			samples[i] = bakePoint{x: tick, y: valueAt(tick), shape: "l"}
		}
		anchors := []int{0}
		if i := slices.Index(ticks, span.start); i > 0 && i < len(ticks)-1 {
			anchors = append(anchors, i)
		}
		anchors = append(anchors, len(samples)-1)
		var points []bakePoint
		for i := 0; i+1 < len(anchors); i++ {
			points = append(points, simplifyPitch(samples[anchors[i]:anchors[i+1]+1])...)
		}
		points = append(points, samples[len(samples)-1])
		snapped := float64(notes[index].tone * 100)
		if index > 0 && spans[index-1].end == span.start {
			// OpenUtauはノートの点を最初の点の手前の格子から足し始める。
			// 前のノートの区間では前のノートの高さを基準に足すので、そこを前のノートの高さで埋めて差を0にする。
			snapped = float64(notes[index-1].tone * 100)
			if lead := min(bakeInterval, start-spans[index-1].start); lead > 0 {
				var leading []bakePoint
				leading = append(leading, bakePoint{x: start - lead, y: snapped, shape: "l"})
				if points[0].y != snapped && lead > 1 {
					leading = append(leading, bakePoint{x: start - 1, y: snapped, shape: "l"})
				}
				points = append(leading, points...)
			}
		}
		notes[index].points = points
		notes[index].snapFirst = math.Abs(points[0].y-snapped) < 1e-9
	}
	return notes
}

// 端の除き方はOpenUtauの採譜と同じ。
func noteTone(span noteSpan, ticksPerMS float64, centsAt func(tick float64) float64) int {
	duration := span.end - span.start
	trim := math.Min(ticksPerMS*25, float64(duration)*0.15)
	var values []float64
	for tick := float64(span.start) + trim; tick <= float64(span.end)-trim; tick += bakeInterval {
		values = append(values, centsAt(tick))
	}
	if len(values) == 0 {
		values = append(values, centsAt(float64(span.start+span.end)/2))
	}
	sort.Float64s(values)
	median := values[len(values)/2]
	if len(values)%2 == 0 {
		median = (values[len(values)/2-1] + median) / 2
	}
	return min(127, max(0, int(math.Round(median/100))))
}

// ノートの終わりで横切るときは、曲線がそこで途切れていてもよいように、横切らないものとして扱う。
func lastCrossing(span noteSpan, target float64, centsAt func(tick float64) float64, endValue func(tick int) float64) (int, bool) {
	lower := span.start + (span.end-span.start)/2
	after := endValue(span.end) - target
	for tick := span.end - 1; tick >= lower; tick-- {
		before := centsAt(float64(tick)) - target
		if before*after <= 0 {
			if math.Abs(after) <= math.Abs(before) {
				tick++
			}
			return tick, tick < span.end
		}
		after = before
	}
	return 0, false
}

// simplifyPitchは、Ramer–Douglas–Peuckerで点を減らす。距離は縦の差で測る（OpenUtauのBake Pitchと同じ）。最後の点は返さない。
func simplifyPitch(points []bakePoint) []bakePoint {
	if len(points) <= 2 {
		first := points[0]
		first.shape = "l"
		return []bakePoint{first}
	}
	first := points[0]
	bestShape, bestDistance := "", math.Inf(1)
	for _, shape := range []string{"l", "io", "i", "o"} {
		if distance, _ := shapeDistance(points, shape); distance < bestDistance {
			bestShape, bestDistance = shape, distance
		}
	}
	if bestDistance <= bakeEpsilon {
		first.shape = bestShape
		return []bakePoint{first}
	}
	_, split := shapeDistance(points, "l")
	return append(simplifyPitch(points[:split+1]), simplifyPitch(points[split:])...)
}

func shapeDistance(points []bakePoint, shape string) (float64, int) {
	first, last := points[0], points[len(points)-1]
	distance, index := 0.0, len(points)/2
	for i := 1; i < len(points)-1; i++ {
		d := math.Abs(points[i].y - interpolateShape(float64(first.x), float64(last.x), first.y, last.y, float64(points[i].x), shape))
		if d > distance {
			distance, index = d, i
		}
	}
	return distance, index
}

// interpolateShapeはOpenUtauのMusicMath.InterpolateShapeと同じ式。
func interpolateShape(x0, x1, y0, y1, x float64, shape string) float64 {
	if x1-x0 < 1e-9 {
		return y1
	}
	ratio := (x - x0) / (x1 - x0)
	switch shape {
	case "io":
		return y0 + (y1-y0)*(1-math.Cos(ratio*math.Pi))/2
	case "i":
		return y0 + (y1-y0)*(1-math.Cos(ratio*math.Pi/2))
	case "o":
		return y0 + (y1-y0)*math.Sin(ratio*math.Pi/2)
	}
	return y0 + (y1-y0)*ratio
}
