//go:build !js

package classic

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render/base"
	"github.com/yh2237/UtauTTS/internal/wavfile"
	"github.com/yh2237/audiodsp/wav"
)

func TestEncodeUtauPitchAndFormatNumber(t *testing.T) {
	if got := formatUtauNumber(250.0); got != "250" {
		t.Fatalf("formatUtauNumber(250.0) = %q, want 250", got)
	}
	if got := formatUtauNumber(12.5); got != "12.5" {
		t.Fatalf("formatUtauNumber(12.5) = %q, want 12.5", got)
	}
	if got := encodeUtauPitch([]int{0, 0, 0, 100}); got != "AA#2#Bk" {
		t.Fatalf("encodeUtauPitch = %q, want AA#2#Bk", got)
	}
	if got := midiToneName(69); got != "A4" {
		t.Fatalf("midiToneName(69) = %q, want A4", got)
	}
}

func TestDiscoverToolsFindsResamplersAndWavtools(t *testing.T) {
	root := t.TempDir()
	ext := ".sh"
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	resPath := filepath.Join(root, "resamplers", "moresampler", "moresampler"+ext)
	wtPath := filepath.Join(root, "wavtools", "wavtool4vcv"+ext)
	ignored := filepath.Join(root, "resamplers", "moresampler", "readme.txt")
	for _, p := range []string{resPath, wtPath, ignored} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	catalog := DiscoverTools([]string{root})
	if len(catalog.Resamplers) != 1 || catalog.Resamplers[0].ID != "moresampler/moresampler"+ext {
		t.Fatalf("unexpected resamplers: %+v", catalog.Resamplers)
	}
	if len(catalog.Wavtools) != 3 {
		t.Fatalf("expected 2 built-in + 1 external wavtool, got %+v", catalog.Wavtools)
	}
	if catalog.Wavtools[0].ID != base.WavtoolConvergence || !catalog.Wavtools[0].BuiltIn {
		t.Fatalf("first wavtool should be built-in convergence, got %+v", catalog.Wavtools[0])
	}

	renderer := New([]string{root})
	resolved, err := renderer.resampler(base.ClassicConfig{Resampler: "moresampler"})
	if err != nil || resolved.Path != resPath {
		t.Fatalf("resampler = %q, %v; want %q", resolved.Path, err, resPath)
	}
	kind, resolvedWT, err := renderer.wavtool(base.ClassicConfig{Wavtool: "wavtool4vcv"})
	if err != nil || kind != "external" || resolvedWT != wtPath {
		t.Fatalf("wavtool = %q, %q, %v", kind, resolvedWT, err)
	}
	first, err := renderer.resampler(base.ClassicConfig{})
	if err != nil || first.ID != catalog.Resamplers[0].ID {
		t.Fatalf("empty resampler = %+v, %v; want the first one", first, err)
	}
}

func TestDiscoverToolsIncludesWindowsCmdBatch(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows command scripts only")
	}
	root := t.TempDir()
	resPath := filepath.Join(root, "resamplers", "cmdres", "resampler.cmd")
	if err := os.MkdirAll(filepath.Dir(resPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resPath, []byte("@exit /b 0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if catalog := DiscoverTools([]string{root}); len(catalog.Resamplers) != 1 || catalog.Resamplers[0].Path != resPath {
		t.Fatalf("catalog = %+v", catalog.Resamplers)
	}
}

func TestSanitizeClassicEnvelopeHandlesShortMora(t *testing.T) {
	// 短いモーラでp4 < p2になり得る極端なエンベロープ。
	raw := []base.EnvelopePoint{
		{XMS: -30, Y: 0},
		{XMS: 20, Y: 1},
		{XMS: 20, Y: 1},
		{XMS: 20, Y: 1},
		{XMS: 10, Y: 0},
	}
	fixed := sanitizeClassicEnvelope(raw)
	for i := 1; i < len(fixed); i++ {
		if fixed[i].XMS < fixed[i-1].XMS {
			t.Fatalf("envelope not monotonic: %+v", fixed)
		}
	}
}

func TestConvergencePreventsOppositePhaseCancellation(t *testing.T) {
	const (
		sr   = 44100
		f0   = 220.0
		durS = 0.14
	)
	n := int(sr * durS)
	waveA := make([]float64, n)
	waveB := make([]float64, n)
	posBSamples := base.MsToFrames(80, sr)
	for i := 0; i < n; i++ {
		waveA[i] = 0.5 * math.Sin(2*math.Pi*f0*float64(i)/sr)
		// 重なり時刻でwaveAと厳密に逆位相（180度ズレ）になるよう生成する。
		waveB[i] = 0.5 * math.Sin(2*math.Pi*f0*float64(i+posBSamples)/sr+math.Pi)
	}
	for _, overlap := range []float64{10, 30} {
		envA := []base.EnvelopePoint{{XMS: 0, Y: 0}, {XMS: 5, Y: 1}, {XMS: 5, Y: 1}, {XMS: 80, Y: 1}, {XMS: 80 + overlap, Y: 0}}
		envB := []base.EnvelopePoint{{XMS: -overlap, Y: 0}, {XMS: 0, Y: 1}, {XMS: 0, Y: 1}, {XMS: 80, Y: 1}, {XMS: 110, Y: 0}}
		segments := []mixSegment{
			{positionMS: 0, skipMS: 0, wave: waveA, envelope: envA, f0Hz: f0},
			{positionMS: 80, skipMS: 0, wave: waveB, envelope: envB, f0Hz: f0},
		}

		simple := mixSegments(segments, sr, base.MsToFrames(200, sr), false)
		conv := mixSegments(segments, sr, base.MsToFrames(200, sr), true)

		rms := func(buf []float64, startMS, endMS float64) float64 {
			s, e := base.MsToFrames(startMS, sr), base.MsToFrames(endMS, sr)
			sum := 0.0
			for i := s; i < e && i < len(buf); i++ {
				sum += buf[i] * buf[i]
			}
			return math.Sqrt(sum / float64(max(1, e-s)))
		}
		simpleRMS := rms(simple, 80+overlap/3, 80+2*overlap/3)
		convRMS := rms(conv, 80+overlap/3, 80+2*overlap/3)
		bodyRMS := rms(conv, 30, 50)
		if !(convRMS > simpleRMS*2.0) {
			t.Fatalf("convergence did not fix opposite-phase dip: simpleRMS=%.4f convRMS=%.4f bodyRMS=%.4f", simpleRMS, convRMS, bodyRMS)
		}
		if convRMS < bodyRMS*0.8 {
			t.Fatalf("convergence overlap RMS too low: convRMS=%.4f vs bodyRMS=%.4f", convRMS, bodyRMS)
		}
	}
}

func TestMixSegmentChannelsPansEachSegment(t *testing.T) {
	const sr = 1000
	wave := make([]float64, 40)
	for i := range wave {
		wave[i] = .25
	}
	segments := []mixSegment{
		{positionMS: 0, wave: wave, gains: []float64{1, 0}},
		{positionMS: 20, wave: wave, gains: []float64{0, 1}},
	}
	mono := mixSegments(segments, sr, 0, false)
	stereo := mixSegmentChannels(segments, sr, 0, false, 2)
	if len(stereo) != 2*len(mono) {
		t.Fatalf("stereo length = %d, want %d", len(stereo), 2*len(mono))
	}
	for frame, want := range []struct{ left, right float64 }{{.25, 0}, {.25, .25}, {0, .25}} {
		index := frame*20 + 10
		if stereo[2*index] != want.left || stereo[2*index+1] != want.right {
			t.Fatalf("frame %d = %v/%v, want %v/%v", index, stereo[2*index], stereo[2*index+1], want.left, want.right)
		}
	}
}

func TestClassicRendererWithFakeResamplerAndWavtool(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("uses Windows .bat fake tools; Go unit tests cover cross-platform logic")
	}
	dir := t.TempDir()
	srcWAV := filepath.Join(dir, "あ 原音.wav")
	payload := `{"formants":[440,880]}`
	if err := os.WriteFile(srcWAV, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	data := make([]int16, 44100/4)
	for i := range data {
		data[i] = int16(12000 * math.Sin(2*math.Pi*220*float64(i)/44100))
	}
	if err := wavfile.Write(filepath.Join(dir, "output.wav"), &wav.PCM{SampleRate: 44100, Channels: 1, Data: data}); err != nil {
		t.Fatal(err)
	}

	fakeResampler := filepath.Join(dir, "resamplers", "fake.bat")
	if err := os.MkdirAll(filepath.Dir(fakeResampler), 0o755); err != nil {
		t.Fatal(err)
	}
	frq := strings.TrimSuffix(srcWAV, ".wav") + "_wav.frq"
	if err := os.WriteFile(frq, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "expected.wav"), []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	batch := "@echo off\r\n" +
		"if not \"%~dp1\"==\"%~dp2\" exit /b 1\r\n" +
		"if not \"%~3\"==\"C4\" exit /b 1\r\n" +
		"if not exist \"%~dpn1_wav.frq\" exit /b 1\r\n" +
		"echo changed >\"%~dpn1_wav.frq\"\r\n" +
		"echo analysis >\"%~1.llsm\"\r\n" +
		"fc /b %1 \"%~dp0..\\expected.wav\" >nul || exit /b 1\r\n" +
		"copy /Y \"%~dp0..\\output.wav\" %2 >nul\r\n"
	if err := os.WriteFile(fakeResampler, []byte(batch), 0o755); err != nil {
		t.Fatal(err)
	}

	fakeWavtool := filepath.Join(dir, "wavtools", "fakewt.bat")
	if err := os.MkdirAll(filepath.Dir(fakeWavtool), 0o755); err != nil {
		t.Fatal(err)
	}
	wavtoolLog := filepath.Join(dir, "wavtool-args.txt")
	wtBat := "@echo off\r\n" +
		">>\"" + wavtoolLog + "\" echo %1 %2 %9\r\n" +
		"copy /Y %2 \"%~1.whd\" >nul\r\n" +
		"type nul > \"%~1.dat\"\r\n"
	if err := os.WriteFile(fakeWavtool, []byte(wtBat), 0o755); err != nil {
		t.Fatal(err)
	}

	p := &plan.Plan{
		DurationMS: 200,
		Units: []plan.Unit{
			{Position: 0, Role: "mora", Alias: "a", Source: srcWAV, NoteStartMS: 0, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1},
			{Position: 1, Role: "mora", Alias: "i", Source: srcWAV, NoteStartMS: 100, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1, Flags: "Mt+20"},
		},
	}

	renderer := New([]string{dir})
	panned := plan.Clone(p)
	panned.Units[0].Pan, panned.Units[1].Pan = -100, 100
	for _, wavtool := range []string{base.WavtoolConvergence, "fakewt.bat"} {
		stereo, err := base.RenderPlan(renderer, plan.Clone(panned), base.Config{
			RenderSettings: base.RenderSettings{Renderer: base.RendererClassic, Resampler: "fake.bat", Wavtool: wavtool},
		})
		if err != nil {
			t.Fatalf("classic render (%s, panned) failed: %v", wavtool, err)
		}
		if stereo.Channels != 2 || len(stereo.Data) == 0 || len(stereo.Data)%2 != 0 {
			t.Fatalf("panned %s render = %d channels, %d samples", wavtool, stereo.Channels, len(stereo.Data))
		}
	}
	if data, err := os.ReadFile(frq); err != nil || string(data) != "original" {
		t.Fatalf("original FRQ changed: %q %v", data, err)
	}
	if data, err := os.ReadFile(srcWAV + ".llsm"); err != nil || strings.TrimSpace(string(data)) != "analysis" {
		t.Fatalf("missing analysis: %q %v", data, err)
	}
	logged, err := os.ReadFile(wavtoolLog)
	if err != nil {
		t.Fatal(err)
	}
	volumes := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(logged)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[1] == "R" {
			continue
		}
		channel := filepath.Base(filepath.Dir(fields[0]))
		volumes[channel+"/"+filepath.Base(fields[1])] = fields[2]
	}
	near := volumes["left/note-0000.wav"]
	if near == "" || near == "0" || volumes["right/note-0001.wav"] != near ||
		volumes["left/note-0001.wav"] != "0" || volumes["right/note-0000.wav"] != "0" {
		t.Fatalf("wavtool volumes = %v", volumes)
	}
}

func TestClassicUnitPitchHoldsAcrossTheMora(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("uses Windows .bat fake tools")
	}
	dir := t.TempDir()
	srcWAV := filepath.Join(dir, "src.wav")
	data := make([]int16, 44100/4)
	for i := range data {
		data[i] = int16(12000 * math.Sin(2*math.Pi*220*float64(i)/44100))
	}
	if err := wavfile.Write(srcWAV, &wav.PCM{SampleRate: 44100, Channels: 1, Data: data}); err != nil {
		t.Fatal(err)
	}
	fakeResampler := filepath.Join(dir, "resamplers", "fake.bat")
	if err := os.MkdirAll(filepath.Dir(fakeResampler), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeResampler, []byte("@echo off\r\ncopy /Y %1 %2 >nul\r\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &plan.Plan{
		Tone: "A4", DurationMS: 300,
		Units: []plan.Unit{
			{Position: 0, Role: "mora", Alias: "a", Source: srcWAV, NoteStartMS: 0, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1, PitchFactor: 1},
			{Position: 1, Role: "mora", Alias: "i", Source: srcWAV, NoteStartMS: 100, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1, PitchFactor: 2},
			{Position: 2, Role: "mora", Alias: "u", Source: srcWAV, NoteStartMS: 200, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1, PitchFactor: 1},
		},
	}
	target, pitchBase := &base.F0Track{}, &base.F0Track{}
	_, err := base.RenderPlan(New([]string{dir}), p, base.Config{
		RenderSettings: base.RenderSettings{Renderer: base.RendererClassic, Resampler: "fake.bat", Wavtool: base.WavtoolConvergence},
		ApplyPitch:     true,
		TargetF0:       target,
		PitchBase:      pitchBase,
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.Units[0].SourceF0Hz != 0 || math.Abs(pitchBase.Hz[0]-440) > 0.01 {
		t.Fatalf("source F0=%v, base=%v", p.Units[0].SourceF0Hz, pitchBase.Hz[0])
	}
	ratioAt := func(timeMS float64) float64 {
		frame := int(math.Round((timeMS - target.StartMS) / target.FrameMS))
		return target.Hz[frame] / pitchBase.Hz[frame]
	}
	for _, timeMS := range []float64{120, 150, 190} {
		if ratio := ratioAt(timeMS); math.Abs(ratio-2) > 1e-9 {
			t.Fatalf("PIT ratio at %v ms = %v, want 2", timeMS, ratio)
		}
	}
	for _, timeMS := range []float64{50, 250} {
		if ratio := ratioAt(timeMS); math.Abs(ratio-1) > 1e-9 {
			t.Fatalf("PIT leaked to %v ms: ratio %v", timeMS, ratio)
		}
	}
}

func TestClassicResamplerDiskCacheAndLeadingRest(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("uses Windows .bat fake tools")
	}
	dir := t.TempDir()
	prevCache := resamplerCacheDirOverride
	resamplerCacheDirOverride = filepath.Join(dir, "cache")
	defer func() { resamplerCacheDirOverride = prevCache }()

	srcWAV := filepath.Join(dir, "src.wav")
	data := make([]int16, 44100/4)
	for i := range data {
		data[i] = int16(10000 * math.Sin(2*math.Pi*220*float64(i)/44100))
	}
	if err := wavfile.Write(srcWAV, &wav.PCM{SampleRate: 44100, Channels: 1, Data: data}); err != nil {
		t.Fatal(err)
	}

	callDir := filepath.Join(dir, "calls")
	if err := os.MkdirAll(callDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeResampler := filepath.Join(dir, "resamplers", "fake.bat")
	if err := os.MkdirAll(filepath.Dir(fakeResampler), 0o755); err != nil {
		t.Fatal(err)
	}
	bat := "@echo off\r\n" +
		"echo %5>\"" + callDir + "\\%~n2-%5.txt\"\r\n" +
		"copy /Y %1 %2 >nul\r\n"
	if err := os.WriteFile(fakeResampler, []byte(bat), 0o755); err != nil {
		t.Fatal(err)
	}

	wtLog := filepath.Join(dir, "wt.txt")
	fakeWavtool := filepath.Join(dir, "wavtools", "fakewt.bat")
	if err := os.MkdirAll(filepath.Dir(fakeWavtool), 0o755); err != nil {
		t.Fatal(err)
	}
	wtBat := "@echo off\r\n" +
		"echo %2>>\"" + wtLog + "\"\r\n" +
		"if not \"%2\"==\"R\" copy /Y %2 %1 >nul\r\n"
	if err := os.WriteFile(fakeWavtool, []byte(wtBat), 0o755); err != nil {
		t.Fatal(err)
	}

	p := &plan.Plan{
		DurationMS: 260,
		Units: []plan.Unit{
			{Position: 0, Role: "mora", Alias: "a", Source: srcWAV, NoteStartMS: 60, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1},
			{Position: 1, Role: "mora", Alias: "i", Source: srcWAV, NoteStartMS: 160, DurationMS: 100, PreutteranceMS: 20, OverlapMS: 10, ConsonantMS: 30, EnergyFactor: 1, Flags: "Mt+20"},
		},
	}

	renderer := New([]string{dir})
	cfg := base.Config{
		RenderSettings: base.RenderSettings{
			Renderer:  base.RendererClassic,
			Resampler: "fake.bat",
			Wavtool:   "fakewt.bat",
			Flags:     "g-5",
		},
	}

	// 先頭位置 40ms > 1ms のため外部WavtoolにRが入る。
	p1 := plan.Clone(p)
	if _, err := base.RenderPlan(renderer, p1, cfg); err != nil {
		t.Fatalf("first render failed: %v", err)
	}
	if p1.Units[0].Flags != "" || p1.Units[1].Flags != "Mt+20" {
		t.Fatalf("unit.Flags mutated: %q, %q", p1.Units[0].Flags, p1.Units[1].Flags)
	}
	countCalls := func() int {
		entries, err := os.ReadDir(callDir)
		if err != nil {
			return 0
		}
		return len(entries)
	}
	countLines := func(path string) []string {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		var out []string
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if s := strings.TrimSpace(line); s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	if calls := countCalls(); calls != 2 {
		t.Fatalf("first render resampler calls = %d, want 2", calls)
	}
	wtCalls := countLines(wtLog)
	if len(wtCalls) < 3 || wtCalls[0] != "R" {
		t.Fatalf("expected leading R rest in wavtool calls, got %v", wtCalls)
	}

	if _, err := base.RenderPlan(renderer, plan.Clone(p), cfg); err != nil {
		t.Fatalf("second render failed: %v", err)
	}
	if calls := countCalls(); calls != 2 {
		t.Fatalf("second render should hit cache; calls = %d, want 2", calls)
	}

	p3 := plan.Clone(p)
	p3.Units[1].Flags = "Mt+35"
	if _, err := base.RenderPlan(renderer, p3, cfg); err != nil {
		t.Fatalf("third render failed: %v", err)
	}
	if calls := countCalls(); calls != 3 {
		t.Fatalf("third render should only re-run 1 changed unit; calls = %d, want 3", calls)
	}
}

func TestResamplerCacheKeepsSidecarFiles(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	output := filepath.Join(dir, "unit-0000.wav")
	if err := wavfile.Write(output, &wav.PCM{SampleRate: 44100, Channels: 1, Data: make([]int16, 441)}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output+".llsm.tmp", []byte("llsm"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unit-0001.wav.llsm.tmp"), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	cached := storeResamplerCache(cacheDir, "key", output)
	if cached != filepath.Join(cacheDir, "key.wav") {
		t.Fatalf("cached path = %q", cached)
	}
	if got, err := os.ReadFile(cached + ".llsm.tmp"); err != nil || string(got) != "llsm" {
		t.Fatalf("sidecar = %q, %v", got, err)
	}
	if suffixes := sidecarSuffixes(cached); len(suffixes) != 1 || suffixes[0] != ".llsm.tmp" {
		t.Fatalf("sidecars = %v", suffixes)
	}
}

func TestWavtoolInputsAreStagedPerNote(t *testing.T) {
	dir := t.TempDir()
	cached := filepath.Join(dir, "cache.wav")
	if err := os.WriteFile(cached, []byte("wav"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cached+".llsm.tmp", []byte("llsm"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	items := []externalWavtoolItem{{alias: "a", inputWAV: cached}, {alias: "a", inputWAV: cached}}
	staged, err := stageWavtoolInputs(work, items)
	if err != nil {
		t.Fatal(err)
	}
	if staged[0].inputWAV == staged[1].inputWAV || items[0].inputWAV != cached {
		t.Fatalf("staged = %q, %q; original = %q", staged[0].inputWAV, staged[1].inputWAV, items[0].inputWAV)
	}
	for _, item := range staged {
		if got, err := os.ReadFile(item.inputWAV + ".llsm.tmp"); err != nil || string(got) != "llsm" {
			t.Fatalf("sidecar of %q = %q, %v", item.inputWAV, got, err)
		}
	}
	output := filepath.Join(work, "phrase.wav")
	if err := writeWavtoolBatch(toolRunner{}, output, staged); err != nil {
		t.Fatal(err)
	}
	batch, err := os.ReadFile(filepath.Join(work, "temp.bat"))
	if err != nil {
		t.Fatal(err)
	}
	lines := string(batch)
	first := strings.Index(lines, "@set temp=\""+staged[0].inputWAV+"\"")
	second := strings.Index(lines, "@set temp=\""+staged[1].inputWAV+"\"")
	if !strings.Contains(lines, "@set output=\""+output+"\"") || first < 0 || second <= first || strings.Count(lines, "@set temp=") != 2 {
		t.Fatalf("unexpected note order in temp.bat: %q", batch)
	}
}

func TestAmbiguousToolReportsSelectableIDs(t *testing.T) {
	tools := []Tool{{ID: "one/tool.exe"}, {ID: "two/tool.exe"}}
	_, err := matchTool(tools, "tool", "resampler")
	if err == nil || !strings.Contains(err.Error(), tools[0].ID) || !strings.Contains(err.Error(), tools[1].ID) {
		t.Fatalf("ambiguous tool: %v", err)
	}
	got, err := matchTool(tools, "two\\tool.exe", "resampler")
	if err != nil || got.ID != tools[1].ID {
		t.Fatalf("selected %q: %v", got.ID, err)
	}
}

func TestAutoVelocityClampsHugeRatio(t *testing.T) {
	if got := autoVelocity(1e300, 10, true); got != 200 {
		t.Fatalf("velocity = %d, want 200", got)
	}
}

func TestClassicLeadingBeyondOffset(t *testing.T) {
	offset, consonant, cutoff, leading := resamplerTiming(10, 40, -120, 30, 30, 0.5)
	if offset != 0 || consonant != 50 || cutoff != -130 || leading != 20 {
		t.Fatalf("timing = %v %v %v %v", offset, consonant, cutoff, leading)
	}
	wave := make([]float64, 100)
	wave[0] = 0.5
	points := []base.EnvelopePoint{{XMS: -30}, {XMS: -25, Y: 1}, {XMS: 0, Y: 1}, {XMS: 10, Y: 1}, {XMS: 15}}
	got := mixSegments([]mixSegment{{wave: wave, skipMS: leading - 30, envelope: points}}, 1000, 50, false)
	if len(got) != 50 || got[10] != 0.5 {
		t.Fatalf("shifted audio = %v", got)
	}
}

func TestShortCVKeepsConsonantAttack(t *testing.T) {
	p := &plan.Plan{SingleCV: true, Morae: []linguistics.Mora{{Consonant: "sh"}}}
	u := plan.Unit{Role: "mora", Alias: "し", PreutteranceMS: 121.081}
	p.Units = []plan.Unit{u}
	const leading = 60
	v := autoVelocity(u.PreutteranceMS, leading, base.HasCVOnset(p, 0))
	_, _, _, start := resamplerTiming(0, 145, 0, u.PreutteranceMS, leading, math.Exp2(1-float64(v)/100))
	if skip := start - leading; skip < 0 || skip > 1 {
		t.Fatalf("し: skipped %.3f ms at velocity %d", skip, v)
	}
	p.Morae[0].Consonant = ""
	p.Units[0].Alias = "い"
	if v := autoVelocity(u.PreutteranceMS, leading, base.HasCVOnset(p, 0)); v != 100 {
		t.Fatalf("い: velocity %d", v)
	}
}
