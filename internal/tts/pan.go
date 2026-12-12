package tts

import (
	"math"
	"slices"

	"github.com/yh2237/UtauTTS/internal/pan"
	"github.com/yh2237/audiodsp/wav"
)

// panRampMSは、隣とパンが違うときに、境目の前後でなめらかにつなぐ長さ。
const panRampMS = 20.0

// PanSegmentは、StartMSから次の区間の始まりまでのパン。-100が左、100が右。
type PanSegment struct {
	StartMS float64
	Pan     float64
}

// ApplyPanは、区間ごとのパンで左右の音量を変えてステレオにする。どの区間も中央なら、モノラルのpcmをそのまま返す。
// 区間が重ならない参照照合で使う。原音が重なる波形合成では、レンダラーが混ぜるときに振る。
func ApplyPan(pcm *wav.PCM, segments []PanSegment) *wav.PCM {
	if pcm == nil || pcm.Channels != 1 || pcm.SampleRate <= 0 ||
		!slices.ContainsFunc(segments, func(segment PanSegment) bool { return segment.Pan != 0 }) {
		return pcm
	}
	stereo := &wav.PCM{SampleRate: pcm.SampleRate, Channels: 2, Data: make([]int16, 2*len(pcm.Data))}
	segment := 0
	for frame, sample := range pcm.Data {
		ms := float64(frame) * 1000 / float64(pcm.SampleRate)
		for segment+1 < len(segments) && ms >= segments[segment+1].StartMS {
			segment++
		}
		left, right := pan.Gains(panAt(segments, segment, ms))
		stereo.Data[2*frame] = int16(math.Round(float64(sample) * left))
		stereo.Data[2*frame+1] = int16(math.Round(float64(sample) * right))
	}
	return stereo
}

// panAtは、msを中心とするpanRampMSの幅でパンを平均する。境目が1つなら前後panRampMS/2の直線になり、
// 境目どうしがpanRampMSより近くても値が飛ばない。indexはmsを含む区間。
func panAt(segments []PanSegment, index int, ms float64) float64 {
	low, high := ms-panRampMS/2, ms+panRampMS/2
	first := index
	for first > 0 && segments[first].StartMS > low {
		first--
	}
	sum := 0.0
	for i := first; i < len(segments) && (i == first || segments[i].StartMS < high); i++ {
		start, end := low, high
		if i > 0 {
			start = math.Max(low, segments[i].StartMS)
		}
		if i+1 < len(segments) {
			end = math.Min(high, segments[i+1].StartMS)
		}
		if end > start {
			sum += segments[i].Pan * (end - start)
		}
	}
	return sum / panRampMS
}
