//go:build !js

package classic

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/render/base"
)

type mixSegment struct {
	positionMS float64
	skipMS     float64
	wave       []float64
	envelope   []base.EnvelopePoint
	f0Hz       float64
	// gainsはチャンネルごとの倍率。足りないチャンネルは1倍。
	gains []float64
}

// sanitizeClassicEnvelopeは短い話声モーラでもp0<=p1<=p2<=p3<=p4を保ち、
// フェード区間の逆転による音の途切れ・音量落ちを防ぐ。
func sanitizeClassicEnvelope(points []base.EnvelopePoint) []base.EnvelopePoint {
	if len(points) != 5 {
		return points
	}
	out := append([]base.EnvelopePoint(nil), points...)
	p0 := out[0].XMS
	p4 := math.Max(out[4].XMS, p0+10.0)
	fadeIn := math.Max(2.0, out[1].XMS-p0)
	fadeOut := math.Max(2.0, out[4].XMS-out[3].XMS)
	span := p4 - p0
	// フェードインとフェードアウトが重なってピーク1.0に届かない場合は比率を保って縮める。
	if fadeIn+fadeOut > span {
		scale := span / (fadeIn + fadeOut)
		fadeIn *= scale
		fadeOut *= scale
	}
	p1 := math.Min(p0+fadeIn, p4)
	p3 := math.Max(p1, p4-fadeOut)
	p2 := clampFloat(out[2].XMS, p1, p3)
	out[0].XMS = p0
	out[1].XMS = p1
	out[2].XMS = p2
	out[3].XMS = p3
	out[4].XMS = p4
	return out
}

// mixSegmentsは内蔵Wavtool（convergenceまたはsimple）でセグメントを結合する。
// convergenceでは隣接オーバーラップ区間の正規化相互相関で±半周期以内の位相合わせを行い、
// 無声・低相関の境界では定電力寄りのゲイン補正で短モーラ境界の-3dB音量落ちを防ぐ。
func mixSegments(segments []mixSegment, sampleRate int, minFrames int, phaseComp bool) []float64 {
	return mixSegmentChannels(segments, sampleRate, minFrames, phaseComp, 1)
}

// mixSegmentChannelsはchannels本の音声を交互に並べて返す。位相合わせは全チャンネルで共通にし、
// 割れを防ぐ縮小も全チャンネルの最大値でそろえる。
func mixSegmentChannels(segments []mixSegment, sampleRate int, minFrames int, phaseComp bool, channels int) []float64 {
	channels = max(channels, 1)
	if len(segments) == 0 || sampleRate <= 0 {
		return make([]float64, max(0, minFrames)*channels)
	}
	positions := make([]int, len(segments))
	skips := make([]int, len(segments))
	corrections := make([]int, len(segments))
	headUnCorr := make([]float64, len(segments))
	tailUnCorr := make([]float64, len(segments))

	for i, seg := range segments {
		positions[i] = msToFramesSigned(seg.positionMS, sampleRate)
		skips[i] = msToFramesSigned(seg.skipMS, sampleRate)
	}

	if phaseComp {
		for i := 1; i < len(segments); i++ {
			shift, corr := alignBoundaryPhase(
				segments[i-1], positions[i-1]+corrections[i-1], skips[i-1],
				segments[i], positions[i], skips[i],
				sampleRate,
			)
			corrections[i] = shift
			// 相関が低い（無声子音・非周期）境界ほど線形クロスフェードで-3dB落ちるため、
			// 相関値に応じて定電力クロスフェード（sqrt）へ滑らかに寄せる。
			if corr < 0.6 {
				u := clampFloat((0.6-corr)/0.6, 0, 1)
				tailUnCorr[i-1] = u
				headUnCorr[i] = u
			}
		}
		segments = alignCrossfades(segments, corrections, sampleRate)
	}

	totalFrames := minFrames
	for i, seg := range segments {
		length := len(seg.wave) - skips[i]
		if points := seg.envelope; len(points) == 5 && points[4].Y == 0 {
			span := (points[4].XMS - points[0].XMS + seg.skipMS) * float64(sampleRate) / 1000
			length = min(length, int(math.Floor(span))+1-skips[i])
		}
		end := positions[i] + corrections[i] + length
		if end > totalFrames {
			totalFrames = end
		}
	}
	if totalFrames < 0 {
		totalFrames = 0
	}
	mix := make([]float64, totalFrames*channels)

	for i, seg := range segments {
		pos := positions[i] + corrections[i]
		skip := skips[i]
		channelGains := make([]float64, channels)
		for channel := range channelGains {
			channelGains[channel] = 1
			if channel < len(seg.gains) {
				channelGains[channel] = seg.gains[channel]
			}
		}
		for src := max(0, skip); src < len(seg.wave); src++ {
			dst := pos + src - skip
			if dst < 0 || dst >= totalFrames {
				continue
			}
			gain, region := envelopeGainWithRegion(src, sampleRate, seg.skipMS, seg.envelope)
			if gain <= 0 {
				continue
			}
			if phaseComp && gain < 1 {
				u := 0.0
				if region < 0 {
					u = headUnCorr[i]
				} else if region > 0 {
					u = tailUnCorr[i]
				}
				if u > 0 {
					gain = gain*(1-u) + math.Sqrt(gain)*u
				}
			}
			for channel, channelGain := range channelGains {
				mix[dst*channels+channel] += seg.wave[src] * gain * channelGain
			}
		}
	}
	preventClipping(mix, 0.98)
	return mix
}

func alignCrossfades(segments []mixSegment, corrections []int, rate int) []mixSegment {
	out := append([]mixSegment(nil), segments...)
	for i := 1; i < len(out); i++ {
		delta := float64(corrections[i]-corrections[i-1]) * 1000 / float64(rate)
		a, b := out[i-1].envelope, out[i].envelope
		if delta == 0 || len(a) != 5 || len(b) != 5 {
			continue
		}
		start := out[i].positionMS - out[i-1].positionMS
		end := a[4].XMS - a[0].XMS
		if math.Abs(a[3].XMS-a[0].XMS-start) > 1e-6 || math.Abs(b[1].XMS-b[0].XMS-(end-start)) > 1e-6 {
			continue
		}
		if end-start-delta < 2 || a[3].XMS+delta < a[1].XMS || b[1].XMS-delta > b[3].XMS {
			continue
		}
		a = append([]base.EnvelopePoint(nil), a...)
		b = append([]base.EnvelopePoint(nil), b...)
		a[3].XMS += delta
		a[2].XMS = math.Min(a[2].XMS, a[3].XMS)
		b[1].XMS -= delta
		b[2].XMS = math.Max(b[2].XMS, b[1].XMS)
		out[i-1].envelope, out[i].envelope = a, b
	}
	return out
}

// alignBoundaryPhaseは2つの重なるセグメントの境界中央で正規化相互相関を取り、
// ±半周期以内の最適な整数サンプルシフトと最大相関係数を返す。
func alignBoundaryPhase(
	prev mixSegment, prevPos, prevSkip int,
	curr mixSegment, currPos, currSkip int,
	sampleRate int,
) (shift int, bestCorr float64) {
	if len(prev.envelope) != 5 || len(curr.envelope) != 5 {
		return 0, 1
	}
	prevSpan := base.MsToFrames(prev.envelope[4].XMS-prev.envelope[0].XMS, sampleRate)
	currFadeIn := base.MsToFrames(curr.envelope[1].XMS-curr.envelope[0].XMS, sampleRate)
	prevEnd := min(prevPos+len(prev.wave)-prevSkip, prevPos+prevSpan)
	ovStart := max(prevPos, currPos)
	ovEnd := min(prevEnd, currPos+max(currFadeIn, sampleRate/100))
	if ovEnd-ovStart < sampleRate/250 { // 4ms未満の重なりは補正しない
		return 0, 1
	}

	f0 := curr.f0Hz
	if f0 <= 0 {
		f0 = prev.f0Hz
	}
	if f0 <= 0 {
		f0 = 200
	}
	f0 = clampFloat(f0, 60, 800)
	period := int(math.Round(float64(sampleRate) / f0))
	maxLag := max(1, period/2)

	center := (ovStart + ovEnd) / 2
	halfWin := min(max(period, sampleRate/100), (ovEnd-ovStart)/2)
	if halfWin < 16 {
		return 0, 1
	}
	winLen := halfWin * 2

	prevBase := (center - halfWin) - prevPos + prevSkip
	currBase := (center - halfWin) - currPos + currSkip
	if prevBase < 0 || prevBase+winLen > len(prev.wave) {
		return 0, 1
	}
	maxLag = min(maxLag, winLen/2)
	left := max(0, maxLag-currBase)
	right := max(0, currBase+winLen+maxLag-len(curr.wave))
	if winLen-left-right < 32 {
		return 0, 1
	}
	prevBase += left
	currBase += left
	winLen -= left + right

	prevEnergy := 0.0
	for k := 0; k < winLen; k++ {
		v := prev.wave[prevBase+k]
		prevEnergy += v * v
	}
	if prevEnergy < 1e-9 {
		return 0, 1
	}

	bestLag := 0
	bestCorr = -2.0
	// lagはcurrをphrase上で右に動かす量（dst = currPos + lag + ...）。
	// 同じphrase時刻tでcurrの参照サンプルはcurrBase - lagになる。
	for lag := -maxLag; lag <= maxLag; lag++ {
		dot := 0.0
		currEnergy := 0.0
		cStart := currBase - lag
		for k := 0; k < winLen; k++ {
			a := prev.wave[prevBase+k]
			b := curr.wave[cStart+k]
			dot += a * b
			currEnergy += b * b
		}
		if currEnergy < 1e-9 {
			continue
		}
		corr := dot / math.Sqrt(prevEnergy*currEnergy)
		if corr > bestCorr {
			bestCorr = corr
			bestLag = lag
		}
	}
	if bestCorr < 0.25 {
		return 0, max(0, bestCorr)
	}
	return bestLag, bestCorr
}

// envelopeGainWithRegionはゲインと領域（-1=フェードイン, 0=定常, +1=フェードアウト）を返す。
func envelopeGainWithRegion(sample, sampleRate int, skipMS float64, points []base.EnvelopePoint) (float64, int) {
	if len(points) == 0 {
		return 1, 0
	}
	timeMS := float64(sample) / float64(sampleRate) * 1000.0
	shift := -points[0].XMS + skipMS
	if timeMS <= points[0].XMS+shift {
		return points[0].Y, -1
	}
	for index := 1; index < len(points); index++ {
		left, right := points[index-1], points[index]
		if timeMS <= right.XMS+shift {
			span := right.XMS - left.XMS
			gain := left.Y
			if span > 0 {
				progress := (timeMS - (left.XMS + shift)) / span
				gain = left.Y + (right.Y-left.Y)*progress
			}
			region := 0
			if index == 1 {
				region = -1
			} else if index == len(points)-1 {
				region = 1
			}
			return gain, region
		}
	}
	return points[len(points)-1].Y, 1
}

func preventClipping(samples []float64, limit float64) {
	peak := 0.0
	for _, v := range samples {
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak > limit && peak > 0 {
		scale := limit / peak
		for i := range samples {
			samples[i] *= scale
		}
	}
}

func msToFramesSigned(ms float64, sampleRate int) int {
	return int(math.Round(ms * float64(sampleRate) / 1000.0))
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
