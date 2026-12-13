package openutau

import (
	"math"
	"testing"

	"gopkg.in/yaml.v3"
)

const testTicksPerMS = 480.0 * 120 / 60000

// reconstructPitchは、OpenUtauのRenderPhrase（OpenUtau.Core/Render/RenderPhrase.cs）と同じ順で、
// ノートの高さとピッチ点から5tickごとの音高（cent）を作る。ビブラートとPITDは使わない前提。
func reconstructPitch(notes []USTXNote, pitchStart, end int) []float64 {
	pitches := make([]float64, (end-pitchStart)/bakeInterval+1)
	index := 0
	for _, note := range notes {
		for pitchStart+index*bakeInterval < note.Position+note.Duration && index < len(pitches) {
			pitches[index] = float64(note.Tone * 100)
			index++
		}
	}
	for index = max(1, index); index < len(pitches); index++ {
		pitches[index] = pitches[index-1]
	}
	for k, note := range notes {
		noteEnd := note.Position + note.Duration
		var points []bakePoint
		for _, point := range note.Pitch.Data {
			points = append(points, bakePoint{
				x:     note.Position + int(math.Round(point.X*testTicksPerMS)),
				y:     float64(note.Tone*100) + point.Y*10,
				shape: point.Shape,
			})
		}
		if len(points) == 0 {
			points = []bakePoint{{note.Position, float64(note.Tone * 100), "io"}, {noteEnd, float64(note.Tone * 100), "io"}}
		}
		if k == 0 && points[0].x > pitchStart {
			points = append([]bakePoint{{pitchStart, points[0].y, "io"}}, points...)
		} else if points[0].x > note.Position {
			points = append([]bakePoint{{note.Position, points[0].y, "io"}}, points...)
		}
		if points[len(points)-1].x < noteEnd {
			points = append(points, bakePoint{noteEnd, points[len(points)-1].y, "io"})
		}
		index = max(0, int(float64(points[0].x-pitchStart)/bakeInterval))
		for i := 0; i+1 < len(points); i++ {
			x := pitchStart + index*bakeInterval
			for x < points[i+1].x && index < len(pitches) {
				pitch := interpolateShape(float64(points[i].x), float64(points[i+1].x), points[i].y, points[i+1].y, float64(x), points[i].shape)
				base := float64(note.Tone * 100)
				if k > 0 && x < notes[k-1].Position+notes[k-1].Duration {
					base = float64(notes[k-1].Tone * 100)
				}
				pitches[index] += pitch - base
				index++
				x += bakeInterval
			}
		}
	}
	return pitches
}

func assertReconstruction(t *testing.T, notes []USTXNote, centsAt func(ms float64) float64, maxError, meanError float64) {
	t.Helper()
	// OpenUtauの5tickの格子は先頭の原音の先行発声で決まるので、ずらしても合うことを確かめる。
	for _, offset := range []int{0, 2, 4} {
		pitchStart := notes[0].Position - 60 - offset
		last := notes[len(notes)-1]
		pitches := reconstructPitch(notes, pitchStart, last.Position+last.Duration)
		worst, total, count := 0.0, 0.0, 0
		for _, note := range notes {
			for index := range pitches {
				tick := pitchStart + index*bakeInterval
				if tick < note.Position || tick >= note.Position+note.Duration {
					continue
				}
				diff := math.Abs(pitches[index] - centsAt(float64(tick)/testTicksPerMS))
				worst = math.Max(worst, diff)
				total += diff
				count++
			}
		}
		if worst > maxError || total/float64(count) > meanError {
			t.Fatalf("grid offset %d: reconstruction error max %.2f mean %.2f cents, want <= %.1f and <= %.1f", offset, worst, total/float64(count), maxError, meanError)
		}
	}
}

func parseExportedNotes(t *testing.T, data []byte) []USTXNote {
	t.Helper()
	var got USTXProject
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	return got.VoiceParts[0].Notes
}

func speechContour(ms float64) float64 {
	return 6000 + 300*math.Exp(-math.Pow((ms-300)/200, 2)) - 0.2*ms + 30*math.Sin(ms/40)
}

func renditionUtterance() (UtauTTSUtterance, *Rendition) {
	morae := []UtauTTSMora{
		{Mora: "こ", Vowel: "o"}, {Mora: "ん", Vowel: "n"}, {Mora: "に", Vowel: "i"}, {Mora: "ち", Vowel: "i"},
		{Mora: "は", Vowel: "a"}, {Pause: true}, {Mora: "あ", Vowel: "a"}, {Mora: "ー", Vowel: "a"}, {Mora: "め", Vowel: "e"},
	}
	durations := []float64{110, 90, 130, 100, 160, 200, 120, 140, 150}
	contour := Contour{StartMS: -100, FrameMS: 10}
	for ms := -100.0; ms <= 1500; ms += 10 {
		contour.Cents = append(contour.Cents, speechContour(ms))
	}
	rendition := &Rendition{Phonemizer: "OpenUtau.Plugin.Builtin.JapaneseVCVPhonemizer", Pitch: contour}
	start := 0.0
	for _, duration := range durations {
		rendition.Morae = append(rendition.Morae, RenditionMora{StartMS: start, DurationMS: duration})
		start += duration
	}
	return UtauTTSUtterance{
		Text: "こんにちは、あーめ", VoicebankID: "bank", Tone: "C4",
		AnalysisCache: UtauTTSAnalysisCache{Morae: morae},
	}, rendition
}

func TestExportUSTXRenditionReconstructsPitch(t *testing.T) {
	utterance, rendition := renditionUtterance()
	data, err := ExportUSTX(&UtauTTSProject{Utterances: []UtauTTSUtterance{utterance}}, ExportOptions{Renditions: []*Rendition{rendition}})
	if err != nil {
		t.Fatal(err)
	}
	notes := parseExportedNotes(t, data)
	if len(notes) != 8 {
		t.Fatalf("notes = %d, want 8", len(notes))
	}
	assertReconstruction(t, notes, rendition.Pitch.At, 15, 3)

	points := 0
	for index, note := range notes {
		points += len(note.Pitch.Data)
		mora := rendition.Morae[index]
		if index >= 5 {
			mora = rendition.Morae[index+1]
		}
		center := speechContour(mora.StartMS + mora.DurationMS/2)
		if math.Abs(float64(note.Tone*100)-center) > 100 {
			t.Fatalf("note %d tone %d is far from the contour %.0f", index, note.Tone, center)
		}
	}
	// 10msごとに点を打つと1300ms分で130点を超える。
	if points > 50 {
		t.Fatalf("pitch points = %d, want the curve simplified", points)
	}
	if notes[4].Lyric != "は" || notes[5].Position <= notes[4].Position+notes[4].Duration || notes[6].Lyric != "+あ" {
		t.Fatalf("pause and long vowel were not kept: %+v", notes)
	}
}

func TestExportUSTXRenditionHandsOffAtCrossing(t *testing.T) {
	// 「あ」の後半で「い」の高さへ上がる。上がり始めは「あ」の高さを横切る。
	contour := Contour{StartMS: 0, FrameMS: 10}
	for ms := 0.0; ms <= 300; ms += 10 {
		cents := 6000 - 20.0
		if ms > 70 {
			cents = 6000 + math.Min(200, (ms-80)*4)
		}
		contour.Cents = append(contour.Cents, cents)
	}
	utterance := UtauTTSUtterance{
		VoicebankID: "bank", Tone: "C4",
		AnalysisCache: UtauTTSAnalysisCache{Morae: []UtauTTSMora{{Mora: "あ"}, {Mora: "い"}}},
	}
	rendition := &Rendition{Pitch: contour, Morae: []RenditionMora{{StartMS: 0, DurationMS: 150}, {StartMS: 150, DurationMS: 150}}}
	data, err := ExportUSTX(&UtauTTSProject{Utterances: []UtauTTSUtterance{utterance}}, ExportOptions{Renditions: []*Rendition{rendition}})
	if err != nil {
		t.Fatal(err)
	}
	notes := parseExportedNotes(t, data)
	if notes[0].Tone != 60 || notes[1].Tone != 62 {
		t.Fatalf("tones = %d, %d, want 60, 62", notes[0].Tone, notes[1].Tone)
	}
	first, second := notes[0].Pitch.Data, notes[1].Pitch.Data
	last := first[len(first)-1]
	if last.Y != 0 || last.X >= 150 {
		t.Fatalf("first note must end at its own pitch where the curve crosses it: %+v", first)
	}
	if second[1].X != -roundThousandth(150-last.X) || second[0].Y != -20 || second[1].Y != -20 || !notes[1].Pitch.SnapFirst {
		t.Fatalf("second note must start from the first note's pitch at the crossing: %+v snap=%v", second, notes[1].Pitch.SnapFirst)
	}
	assertReconstruction(t, notes, contour.At, 12, 2)
}

func TestExportUSTXRenditionAdjustments(t *testing.T) {
	utterance, rendition := renditionUtterance()
	volume, preutter, overlap := 70.0, 12.5, -5.0
	rendition.Morae[2].Volume = &volume
	rendition.Morae[2].PreutterDelta = &preutter
	rendition.Morae[3].OverlapDelta = &overlap
	other := utterance
	otherRendition := *rendition
	otherRendition.Phonemizer = "OpenUtau.Plugin.Builtin.JapaneseCVVCPhonemizer"
	data, err := ExportUSTX(&UtauTTSProject{Utterances: []UtauTTSUtterance{utterance, other}},
		ExportOptions{Renditions: []*Rendition{rendition, &otherRendition}})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Tracks []struct {
			Phonemizer string `yaml:"phonemizer"`
		} `yaml:"tracks"`
		VoiceParts []struct {
			Notes []struct {
				PhonemeExpressions []USTXPhonemeExpression `yaml:"phoneme_expressions"`
				PhonemeOverrides   []USTXPhonemeOverride   `yaml:"phoneme_overrides"`
			} `yaml:"notes"`
		} `yaml:"voice_parts"`
	}
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Tracks) != 2 || got.Tracks[0].Phonemizer != rendition.Phonemizer || got.Tracks[1].Phonemizer != otherRendition.Phonemizer {
		t.Fatalf("tracks = %+v, want one track per phonemizer", got.Tracks)
	}
	notes := got.VoiceParts[0].Notes
	if len(notes[2].PhonemeExpressions) != 1 || notes[2].PhonemeExpressions[0] != (USTXPhonemeExpression{Index: 0, Abbr: "vol", Value: 70}) {
		t.Fatalf("volume = %+v", notes[2].PhonemeExpressions)
	}
	if len(notes[2].PhonemeOverrides) != 1 || *notes[2].PhonemeOverrides[0].PreutterDelta != 12.5 || notes[2].PhonemeOverrides[0].OverlapDelta != nil {
		t.Fatalf("preutterance override = %+v", notes[2].PhonemeOverrides)
	}
	if len(notes[3].PhonemeOverrides) != 1 || *notes[3].PhonemeOverrides[0].OverlapDelta != -5 {
		t.Fatalf("overlap override = %+v", notes[3].PhonemeOverrides)
	}
	if len(notes[1].PhonemeOverrides) != 0 || len(notes[1].PhonemeExpressions) != 0 {
		t.Fatalf("unadjusted note = %+v", notes[1])
	}
}

func TestExportUSTXRejectsMismatchedRendition(t *testing.T) {
	utterance, rendition := renditionUtterance()
	rendition.Morae = rendition.Morae[:3]
	if _, err := ExportUSTX(&UtauTTSProject{Utterances: []UtauTTSUtterance{utterance}}, ExportOptions{Renditions: []*Rendition{rendition}}); err == nil {
		t.Fatal("expected a rendition with a different mora count to be rejected")
	}
}
