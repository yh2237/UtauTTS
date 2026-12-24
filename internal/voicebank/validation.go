package voicebank

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/yh2237/UtauTTS/internal/acoustic"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/sourceaudio"
)

type EntryValidation struct {
	Status string
	Checks []string
	Reason string
}

// メモリ上のテスト音源は出典を確認できないためunknownのまま扱う。
func (b *Bank) validateEntry(entry oto.Entry) EntryValidation {
	if b.Root == "" {
		return EntryValidation{Status: "unknown"}
	}
	if entry.OtoPath == "" {
		if _, err := os.Stat(entry.Filename); err != nil {
			return EntryValidation{Status: "unknown"}
		}
	}
	info, statErr := os.Stat(entry.Filename)
	var size, modTime int64
	if statErr == nil {
		size, modTime = info.Size(), info.ModTime().UnixNano()
	}

	b.validationMu.Lock()
	if b.validationCache == nil {
		b.validationCache = make(map[oto.Entry]cachedEntryValidation)
	}
	if cached, ok := b.validationCache[entry]; ok && cached.Size == size && cached.ModTime == modTime {
		b.validationMu.Unlock()
		return cloneEntryValidation(cached.Result)
	}
	b.validationMu.Unlock()

	result := inspectEntryWAV(entry)
	b.validationMu.Lock()
	if cached, ok := b.validationCache[entry]; ok && cached.Size == size && cached.ModTime == modTime {
		result = cached.Result
	} else {
		b.validationCache[entry] = cachedEntryValidation{Result: result, Size: size, ModTime: modTime}
	}
	b.validationMu.Unlock()
	return cloneEntryValidation(result)
}

type cachedEntryValidation struct {
	Result  EntryValidation
	Size    int64
	ModTime int64
}

func (c candidateContext) validateEntry(entry oto.Entry) EntryValidation {
	if c.validated != nil {
		if cached, ok := c.validated[entry]; ok {
			return cloneEntryValidation(cached)
		}
	}
	var result EntryValidation
	if !c.metadataOnly {
		result = c.bank.validateEntry(entry)
	} else if invalid := invalidSource(entry); invalid.Status != "" {
		result = invalid
	} else if info, err := os.Stat(entry.Filename); err != nil || !info.Mode().IsRegular() {
		result = EntryValidation{Status: "unusable", Reason: "missing-source"}
	} else {
		result = EntryValidation{Status: "unknown"}
	}
	if c.validated != nil {
		c.validated[entry] = result
	}
	return cloneEntryValidation(result)
}

const (
	maxOtoValueMS       = 1e9
	minSourceSampleRate = 8000
	maxSourceSampleRate = 192000
)

func invalidSource(entry oto.Entry) EntryValidation {
	if strings.TrimSpace(entry.Filename) == "" {
		return EntryValidation{Status: "unusable", Reason: "missing-source"}
	}
	for _, field := range []struct {
		name  string
		value float64
	}{
		{"offset", entry.Offset}, {"fixed", entry.Fixed}, {"blank", entry.Blank},
		{"preutterance", entry.Preutterance}, {"overlap", entry.Overlap},
	} {
		if math.IsNaN(field.value) || math.IsInf(field.value, 0) {
			return EntryValidation{Status: "unusable", Reason: "oto-non-finite-" + field.name}
		}
		if field.value < -maxOtoValueMS || field.value > maxOtoValueMS {
			return EntryValidation{Status: "unusable", Reason: "oto-out-of-range-" + field.name}
		}
	}
	return EntryValidation{}
}

func inspectEntryWAV(entry oto.Entry) EntryValidation {
	if invalid := invalidSource(entry); invalid.Status != "" {
		return invalid
	}
	pcm, mono, err := sourceaudio.ReadMono(filepath.Clean(entry.Filename))
	if err != nil {
		return EntryValidation{Status: "unusable", Reason: fmt.Sprintf("wav-read: %v", err)}
	}
	if pcm.SampleRate < minSourceSampleRate || pcm.SampleRate > maxSourceSampleRate {
		return EntryValidation{Status: "unusable", Reason: fmt.Sprintf("wav-sample-rate: %d", pcm.SampleRate)}
	}
	start, end, err := sourceaudio.TrimFrames(pcm, entry.Offset, entry.Blank)
	if err != nil {
		return EntryValidation{Status: "unusable", Reason: fmt.Sprintf("trim-range: %v", err)}
	}
	frames := end - start
	if frames < 32 {
		return EntryValidation{Status: "unusable", Reason: fmt.Sprintf("trim-too-short: %d frames", frames)}
	}
	mono = mono[start:end]
	rms := acoustic.RMS(mono)
	if rms < 1e-5 {
		return EntryValidation{Status: "unusable", Reason: "trim-silent"}
	}
	checks := []string{"wav-readable", "trim-valid", "trim-non-silent"}
	status := "usable"
	mean, clipped := 0.0, 0
	for _, sample := range mono {
		mean += sample
		if math.Abs(sample) >= 0.999 {
			clipped++
		}
	}
	mean /= float64(len(mono))
	if clipped > len(mono)/100 || math.Abs(mean) > math.Max(0.08, rms*0.35) {
		status = "degraded"
		if clipped > len(mono)/100 {
			checks = append(checks, "clipping-detected")
		}
		if math.Abs(mean) > math.Max(0.08, rms*0.35) {
			checks = append(checks, "dc-offset-detected")
		}
	}
	return EntryValidation{
		Status: status,
		Checks: checks,
	}
}

func cloneEntryValidation(result EntryValidation) EntryValidation {
	result.Checks = append([]string(nil), result.Checks...)
	return result
}
