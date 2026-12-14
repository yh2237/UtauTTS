package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/yh2237/audiodsp/wav"
)

func compare(out io.Writer, reference, candidate string) (bool, error) {
	info, err := os.Stat(reference)
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return compareAudio(out, reference, candidate)
	}
	left, err := readCalls(reference)
	if err != nil {
		return false, err
	}
	right, err := readCalls(candidate)
	if err != nil {
		return false, err
	}
	fmt.Fprintf(out, "calls: %d / %d\n", len(left), len(right))
	different := false
	for i, a := range left {
		for j, b := range right {
			if b.Audio != "" && a.Source == b.Source && slices.Equal(a.Args, b.Args) {
				changed, err := compareCall(out, a, b)
				if err != nil {
					return false, err
				}
				different = different || changed
				left[i].Audio, right[j].Audio = "", ""
				break
			}
		}
	}
	unmatched := func(calls []call, source string) int {
		index := -1
		for i, c := range calls {
			if c.Audio != "" && c.Source == source {
				if index != -1 {
					return -1
				}
				index = i
			}
		}
		return index
	}
	for i, a := range left {
		if a.Audio == "" || unmatched(left, a.Source) != i {
			continue
		}
		if j := unmatched(right, a.Source); j >= 0 {
			if _, err := compareCall(out, a, right[j]); err != nil {
				return false, err
			}
			different = true
			left[i].Audio, right[j].Audio = "", ""
		}
	}
	for i, calls := range [][]call{left, right} {
		for _, c := range calls {
			if c.Audio != "" {
				fmt.Fprintf(out, "unmatched %s: %s source=%s args=%q\n", []string{"reference", "candidate"}[i], filepath.Base(c.Audio), c.Source, c.Args)
				different = true
			}
		}
	}
	return different, nil
}

func compareCall(out io.Writer, a, b call) (bool, error) {
	fmt.Fprintf(out, "%s / %s\n", filepath.Base(a.Audio), filepath.Base(b.Audio))
	different := a.Engine != b.Engine
	if different {
		fmt.Fprintln(out, "  resampler SHA-256 differs")
	}
	for k, key := range fields {
		if a.Args[k] != b.Args[k] {
			fmt.Fprintf(out, "  %s: %q / %q\n", key, a.Args[k], b.Args[k])
			different = true
		}
	}
	changed, err := compareAudio(out, a.Audio, b.Audio)
	return different || changed, err
}

func bounds(p *wav.PCM) string {
	first, last := -1, -1
	for i, x := range p.Data {
		if x > 32 || x < -32 {
			if first < 0 {
				first = i / p.Channels
			}
			last = i / p.Channels
		}
	}
	if first < 0 {
		return "silent"
	}
	return fmt.Sprintf("%.3f..%.3f ms", float64(first)*1000/float64(p.SampleRate), float64(last+1)*1000/float64(p.SampleRate))
}

func compareAudio(out io.Writer, reference, candidate string) (bool, error) {
	a, err := wav.ReadFile(reference)
	if err != nil {
		return false, fmt.Errorf("%s: %w", reference, err)
	}
	b, err := wav.ReadFile(candidate)
	if err != nil {
		return false, fmt.Errorf("%s: %w", candidate, err)
	}
	if a.SampleRate != b.SampleRate || a.Channels != b.Channels {
		fmt.Fprintf(out, "  format: %d Hz %d ch / %d Hz %d ch\n", a.SampleRate, a.Channels, b.SampleRate, b.Channels)
		return true, nil
	}
	n := min(len(a.Data), len(b.Data))
	if n == 0 {
		return false, fmt.Errorf("empty PCM: %s or %s", reference, candidate)
	}
	peak := 0
	sum := 0.0
	for i, v := range a.Data[:n] {
		delta := int(v) - int(b.Data[i])
		peak = max(peak, delta, -delta)
		sum += float64(delta) * float64(delta)
	}
	fmt.Fprintf(out, "  %d Hz, %d ch, frames: %d / %d, |PCM16| > 32: %s / %s, overlap peak: %d, RMSE: %.4f\n", a.SampleRate, a.Channels, len(a.Data)/a.Channels, len(b.Data)/b.Channels, bounds(a), bounds(b), peak, math.Sqrt(sum/float64(n)))
	if len(a.Data) != len(b.Data) {
		tail := a.Data[n:]
		if len(tail) == 0 {
			tail = b.Data[n:]
		}
		extraPeak := 0
		for _, x := range tail {
			extraPeak = max(extraPeak, int(x), -int(x))
		}
		fmt.Fprintf(out, "  extra frames: %d, peak: %d\n", len(tail)/a.Channels, extraPeak)
	}
	return peak != 0 || len(a.Data) != len(b.Data), nil
}
