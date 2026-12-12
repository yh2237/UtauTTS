package refspeech

import (
	"math"
	"testing"

	"github.com/yh2237/UtauIDX/vocoder"
)

func TestWarpStretchesOneSegment(t *testing.T) {
	warp := NewWarp([]float64{100, 100, 100}, []float64{100, 300, 100})
	if warp == nil {
		t.Fatal("warp is nil")
	}
	// 2番目の区間の半分（出力250ms）は、参照の150msに対応する。
	if got := warp.Map(250); math.Abs(got-150) > 1e-6 {
		t.Fatalf("Map(250) = %v, want 150", got)
	}
	// 区間の後の無音は、長さを変えずにずれる。
	if got := warp.Map(500); math.Abs(got-300) > 1e-6 {
		t.Fatalf("Map(500) = %v, want 300", got)
	}
	if got := warp.Map(-20); got != -20 {
		t.Fatalf("Map(-20) = %v, want -20", got)
	}
}

// 参照で読まれなかった音素は長さ0になる。その区間も伸縮できないと、指定した長さがすべて反映されない。
func TestWarpAcceptsZeroLengthSegments(t *testing.T) {
	warp := NewWarp([]float64{100, 0, 100}, []float64{100, 50, 100})
	if warp == nil {
		t.Fatal("warp is nil")
	}
	if got := warp.Map(125); math.Abs(got-100) > 1e-6 {
		t.Fatalf("Map(125) = %v, want 100", got)
	}
	if got := warp.Map(200); math.Abs(got-150) > 1e-6 {
		t.Fatalf("Map(200) = %v, want 150", got)
	}
	skip := NewWarp([]float64{100, 50, 100}, []float64{100, 0, 100})
	if skip == nil {
		t.Fatal("skip warp is nil")
	}
	if got := skip.Map(100); math.Abs(got-150) > 1e-6 {
		t.Fatalf("Map(100) = %v, want 150", got)
	}
}

func TestWarpRefusesBadSegments(t *testing.T) {
	if NewWarp([]float64{100, -1}, []float64{100, 100}) != nil {
		t.Fatal("negative segment should be refused")
	}
	if NewWarp([]float64{0, 0}, []float64{100, 100}) != nil || NewWarp([]float64{100, 100}, []float64{0, 0}) != nil {
		t.Fatal("zero total should be refused")
	}
	if NewWarp([]float64{100}, []float64{100, 100}) != nil {
		t.Fatal("different lengths should be refused")
	}
	for _, bad := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if NewWarp([]float64{100, bad}, []float64{100, 100}) != nil ||
			NewWarp([]float64{100, 100}, []float64{100, bad}) != nil {
			t.Fatalf("non-finite segment %v should be refused", bad)
		}
	}
	if NewWarp([]float64{math.MaxFloat64, math.MaxFloat64}, []float64{100, 100}) != nil {
		t.Fatal("overflowing cumulative duration should be refused")
	}
}

func TestWarpQueryStretchesFrames(t *testing.T) {
	const dims = 4
	source := make([]float32, 15*dims)
	for i := range 15 {
		for d := range dims {
			source[i*dims+d] = float32(i)
		}
	}
	f0 := make([]float64, 60)
	levels := make([]float64, 60)
	for i := range f0 {
		f0[i] = 100
	}
	warp := NewWarp([]float64{100, 100, 100}, []float64{100, 300, 100})
	channels := map[string][]float32{"a": source, "b": source}
	analysis := vocoder.ReferenceAnalysis{
		Frames: 15, F0: f0, Levels: levels, MouthStatic: source, MouthDelta: source,
		SafeRefAP: make([]float32, 60), IsUV20: make([]bool, 15),
	}
	analysis.SafeRefAP[27] = 0.9
	analysis.IsUV20[6] = true
	warpQuery(warp, 0, channels, map[string]int{"a": dims, "b": dims}, &analysis)
	features, outF0, outLevels, frames := channels["a"], analysis.F0, analysis.Levels, analysis.Frames
	if channels["b"][10*dims] != 6 || analysis.MouthStatic[10*dims] != 6 || analysis.MouthDelta[10*dims] != 6 ||
		!analysis.IsUV20[10] || analysis.SafeRefAP[41] != 0.9 {
		t.Fatal("query channels or analysis were not warped together")
	}
	// 参照は300ms（15フレーム）、出力は500ms（25フレーム）。
	if frames != 25 {
		t.Fatalf("frames = %d, want 25", frames)
	}
	if len(features) != frames*dims || len(outF0) != frames*4 || len(outLevels) != frames*4 {
		t.Fatalf("lengths: features %d, f0 %d, levels %d", len(features), len(outF0), len(outLevels))
	}
	// 最初の区間は変わらない。
	if features[2*dims] != 2 {
		t.Fatalf("first segment frame = %v, want 2", features[2*dims])
	}
	// 2番目の区間は3倍に伸びるので、フレームの進みが遅くなる。
	if features[10*dims] != float32(6) {
		t.Fatalf("second segment frame = %v, want 6", features[10*dims])
	}
}
