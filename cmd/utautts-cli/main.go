package main

import (
	"context"
	"encoding/json"
	"errors"
	flagpkg "flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	utautts "github.com/yh2237/UtauTTS"
	"github.com/yh2237/UtauTTS/internal/appinfo"
	"github.com/yh2237/UtauTTS/internal/entryinput"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/sidecar"
	"github.com/yh2237/UtauTTS/internal/synth"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func main() {
	os.Exit(executeCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func executeCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var jsonOutput bool
	err := runCLIOutput(args, stdin, stdout, stderr, &jsonOutput)
	// --jsonでは結果JSONと重複するため、stderrへは出さない。
	if err != nil && !jsonOutput {
		log.New(stderr, "", log.LstdFlags).Print(err)
		if hint := cliErrorHint(err); hint != "" {
			fmt.Fprintf(stderr, "hint: %s\n", strings.ReplaceAll(hint, "\n", "\n      "))
		}
	}
	return cliExitCode(err)
}

// runCLIOutputはJSONを出したかをjsonOutputへ書き戻す。
func runCLIOutput(args []string, stdin io.Reader, stdout, stderr io.Writer, jsonOutput *bool) (runErr error) {
	flag := flagpkg.NewFlagSet("utautts-cli", flagpkg.ContinueOnError)
	// 解析エラーは自前で整形し、--helpはstdoutへ出す。
	flag.SetOutput(io.Discard)
	flag.Usage = func() {}
	var (
		voicebankPath           string
		reading                 string
		text                    string
		textFile                string
		readingFile             string
		requestFile             string
		tone                    string
		color                   string
		outPath                 string
		planPath                string
		ustxOut                 string
		dictionaryPath          string
		moraDurationsPath       string
		phoneWeightsPath        string
		phoneLengthsPath        string
		moraMS                  float64
		pauseMS                 float64
		leadingPreutteranceMS   float64
		releaseMS               float64
		prosodyPath             string
		manualPitchPath         string
		prosodyFeaturesPath     string
		prosodyFeaturesCase     string
		prosodyPitchOnly        bool
		openJTalkPath           string
		openJTalkDictionaryPath string
		pitchContourPath        string
		pitchContourCase        string
		applyPitch              bool
		intonationStrength      float64
		contextDuration         bool
		contextDurationStrength float64
		boundaryTone            bool
		boundaryToneStrength    float64
		stretchAdapt            bool
		stretchAdaptStrength    float64
		pauseContext            bool
		pauseContextStrength    float64
		timingWarp              bool
		pronunciationCorrection bool
		microprosody            bool
		cvvcTiming              string
		cvvcTransitionGain      float64
		cvvcPreBoundaryFade     bool
		language                string
		phonemizer              string
		aliasPolicy             string
		method                  string
		rendererID              string
		resamplerID             string
		wavtoolID               string
		utauFlags               string
		modelDirectories        []string
		writeText               bool
		writeLab                bool
		textEncoding            string
		showVersion             bool
		listKind                string
		doctor                  bool
		timeout                 time.Duration
	)
	flag.BoolVar(&showVersion, "version", false, "print application version")
	flag.BoolVar(jsonOutput, "json", false, "print result, catalog, doctor, version or error JSON to standard output")
	flag.StringVar(&listKind, "list", "", "list voicebanks, models, renderers, resamplers, or wavtools without synthesizing")
	flag.BoolVar(&doctor, "doctor", false, "inspect selected resources without synthesizing")
	flag.DurationVar(&timeout, "timeout", 0, "synthesis timeout after input and initialization (e.g. 30s; 0 disables)")
	flag.StringVar(&voicebankPath, "voicebank", "", "path to a UTAU voicebank directory")
	flag.StringVar(&reading, "kana", "", "alias of --reading")
	flag.StringVar(&reading, "reading", "", "pronunciation to synthesize (kana, ARPAbet, or Pinyin)")
	flag.StringVar(&text, "text", "", "text to synthesize")
	flag.StringVar(&textFile, "text-file", "", "UTF-8 text file (- reads standard input; exclusive with --text)")
	flag.StringVar(&readingFile, "reading-file", "", "UTF-8 pronunciation file (- reads standard input; exclusive with --reading/--kana)")
	flag.StringVar(&requestFile, "request", "", "synthesis request JSON file (- reads standard input; exclusive with utterance flags)")
	flag.StringVar(&language, "language", "ja", "language: ja, en, zh, es, or pt")
	flag.StringVar(&phonemizer, "phonemizer", "", "phonemizer ID (default: selected by language)")
	flag.StringVar(&tone, "tone", "", "base pitch such as C4, also used with prefix.map (default: C4 for CLASSIC, recorded pitch for WORLD)")
	flag.StringVar(&color, "color", "", "voicebank subbank/color (character.yaml)")
	flag.StringVar(&outPath, "out", "", "output WAV path (- writes standard output)")
	flag.StringVar(&planPath, "plan-out", "", "optional synthesis plan JSON path")
	flag.StringVar(&ustxOut, "ustx-out", "", "optional OpenUtau USTX project path")
	flag.StringVar(&dictionaryPath, "dictionary", "", "optional user dictionary JSON path")
	flag.StringVar(&moraDurationsPath, "mora-durations", "", "optional mora duration JSON path")
	flag.StringVar(&phoneWeightsPath, "phone-weights", "", "optional per-mora phone weight JSON path")
	flag.StringVar(&phoneLengthsPath, "phone-lengths", "", "optional per-mora consonant/vowel length JSON path")
	flag.Float64Var(&moraMS, "mora-ms", synth.DefaultMoraDurationMS, "base mora duration in milliseconds")
	flag.Float64Var(&pauseMS, "pause-ms", synth.DefaultPauseDurationMS, "punctuation pause in milliseconds")
	flag.Float64Var(&leadingPreutteranceMS, "leading-preutterance-ms", 0, "leading preutterance in milliseconds (0 uses oto.ini)")
	flag.Float64Var(&releaseMS, "release-ms", synth.DefaultReleaseMS, "unit release envelope in milliseconds")
	flag.StringVar(&prosodyPath, "prosody", "", "optional prosody model ID")
	flag.StringVar(&manualPitchPath, "manual-pitch", "", "optional mora pitch edit JSON")
	flag.StringVar(&prosodyFeaturesPath, "prosody-features", "", "optional per-case mora-level accent feature JSON")
	flag.StringVar(&prosodyFeaturesCase, "prosody-feature-case", "", "case ID in --prosody-features")
	flag.BoolVar(&prosodyPitchOnly, "prosody-pitch-only", false, "apply only learned pitch and keep fixed duration/energy")
	flag.StringVar(&openJTalkPath, "openjtalk-engine", "", "path to the Open JTalk engine library (default: runtime directory)")
	flag.StringVar(&openJTalkDictionaryPath, "openjtalk-dictionary", "", "path to the Open JTalk dictionary (default: runtime directory)")
	flag.StringVar(&pitchContourPath, "pitch-contours", "", "per-case JSON with pitch_factors for each mora")
	flag.StringVar(&pitchContourCase, "pitch-case", "", "case ID in --pitch-contours")
	flag.BoolVar(&applyPitch, "apply-pitch", synth.DefaultApplyPitch, "apply the pitch curve")
	flag.Float64Var(&intonationStrength, "intonation-strength", synth.DefaultIntonationStrength, "intonation strength (0..8; above 2, larger contour movements are widened more)")
	flag.BoolVar(&contextDuration, "context-duration", synth.DefaultContextDuration, "context-aware Japanese mora duration (C1)")
	flag.Float64Var(&contextDurationStrength, "context-duration-strength", synth.DefaultContextDurationStrength, "context-aware duration strength (0 uses the default 1.0)")
	flag.BoolVar(&boundaryTone, "boundary-tone", synth.DefaultBoundaryTone, "Japanese phrase-final boundary tone (C2)")
	flag.Float64Var(&boundaryToneStrength, "boundary-tone-strength", synth.DefaultBoundaryToneStrength, "boundary tone strength (0 uses the default 1.0)")
	flag.BoolVar(&stretchAdapt, "stretch-adapt", synth.DefaultStretchAdapt, "adapt Japanese mora stretching to voicebank measurements (C3a)")
	flag.Float64Var(&stretchAdaptStrength, "stretch-adapt-strength", synth.DefaultStretchAdaptStrength, "stretch adaptation strength (0 uses the default 1.0)")
	flag.BoolVar(&pauseContext, "pause-context", synth.DefaultPauseContext, "context-aware punctuation pause length (B5)")
	flag.Float64Var(&pauseContextStrength, "pause-context-strength", synth.DefaultPauseContextStrength, "pause context strength (0 uses the default 1.0)")
	flag.BoolVar(&microprosody, "microprosody", synth.DefaultMicroprosody, "add measured consonant-induced F0 microprosody to Japanese WORLD output (utautts-world-phrase)")
	flag.BoolVar(&timingWarp, "timing-warp", synth.DefaultTimingWarp, "warp Japanese WORLD output timing toward learned speech movement (utautts-world-phrase)")
	flag.BoolVar(&pronunciationCorrection, "pronunciation-correction", synth.DefaultPronunciationCorrection, "move the spectral envelope of English, Chinese, Spanish and Portuguese WORLD output toward a learned pronunciation (utautts-world-phrase)")
	flag.StringVar(&cvvcTiming, "cvvc-timing", render.CVVCTimingSequential, "CVVC timing: sequential")
	flag.Float64Var(&cvvcTransitionGain, "cvvc-transition-gain", 0, "CVVC transition volume multiplier (0..1, default 0.35 with CVVC priority, otherwise 1)")
	flag.BoolVar(&cvvcPreBoundaryFade, "cvvc-pre-boundary-fade", false, "fade CVVC transitions out before the following CV consonant")
	flag.StringVar(&aliasPolicy, "alias-policy", string(voicebank.AliasPolicyAuto), "voicebank mode: auto, vcv-prefer, cvvc-prefer, or cv-only")
	flag.StringVar(&method, "method", "", "synthesis method (required): waveform-synthesis or reference-matching")
	flag.StringVar(&rendererID, "renderer", "", "renderer ID: world (default) or classic")
	flag.StringVar(&resamplerID, "resampler", "", "classic renderer resampler ID (under resamplers/) or executable path")
	flag.StringVar(&wavtoolID, "wavtool", "", "classic renderer wavtool ID: convergence (default), simple, or under wavtools/")
	flag.StringVar(&utauFlags, "flags", "", "UTAU-compatible flags string (e.g. g-5B20Mt+15)")
	flag.BoolVar(&writeText, "write-text", false, "write a text file next to the WAV")
	flag.BoolVar(&writeLab, "write-lab", false, "write an HTK label file next to the WAV")
	flag.StringVar(&textEncoding, "text-encoding", sidecar.EncodingUTF8, "text sidecar encoding: utf-8 or shift_jis")
	flag.Func("model-dir", "prosody model `directory` (repeatable)", func(value string) error { modelDirectories = append(modelDirectories, value); return nil })
	// 解析に失敗してもJSONで返せるよう、--jsonを先に読む。
	*jsonOutput = jsonRequested(flag, args)
	if err := flag.Parse(args); err != nil {
		if errors.Is(err, flagpkg.ErrHelp) {
			return cliFailure("output_error", writeUsage(stdout, flag))
		}
		failure := cliFailureHint("flag_parse_error", "run utautts-cli --help to see the flags", err)
		if *jsonOutput {
			if writeErr := writeJSONResponse(stdout, cliResponse{Error: errorReport(failure)}); writeErr != nil {
				return errors.Join(failure, cliFailure("output_error", fmt.Errorf("write result JSON: %w", writeErr)))
			}
		}
		return failure
	}
	var report cliResponse
	if *jsonOutput {
		// Runtimeの終了まで待ち、終了・出力の失敗もJSON結果へ反映する。
		defer func() {
			report.OK = runErr == nil
			if runErr != nil {
				report = cliResponse{Doctor: report.Doctor, Error: errorReport(runErr)}
			}
			if err := writeJSONResponse(stdout, report); err != nil {
				runErr = errors.Join(runErr, cliFailure("output_error", fmt.Errorf("write result JSON: %w", err)))
			}
		}()
	}
	if showVersion {
		if *jsonOutput {
			report.Version = &cliVersionReport{Name: appinfo.Name(), Version: appinfo.Version()}
			return nil
		}
		_, err := fmt.Fprintf(stdout, "%s %s\n", appinfo.Name(), appinfo.Version())
		return cliFailure("output_error", err)
	}
	if timeout < 0 {
		return cliFailureHint("invalid_arguments", "use 0 to disable the timeout", errors.New("--timeout must not be negative"))
	}
	runtimeConfig := synth.RuntimeConfig{
		OpenJTalkPath: openJTalkPath, OpenJTalkDictionary: openJTalkDictionaryPath,
		ModelDirectories: modelDirectories,
	}
	if doctor {
		if conflict := flagOutside(flag, doctorFlags); conflict != "" {
			return cliFailure("invalid_arguments", fmt.Errorf("--doctor cannot be combined with --%s", conflict))
		}
		diagnosis, err := inspectEnvironment(voicebankPath, prosodyPath, runtimeConfig)
		if *jsonOutput {
			report.Doctor = diagnosis
			return err
		}
		if diagnosis != nil {
			err = errors.Join(err, cliFailure("output_error", writeDoctor(stdout, diagnosis)))
		}
		return err
	}
	if listKind != "" {
		if conflict := flagOutside(flag, catalogFlags); conflict != "" {
			return cliFailure("invalid_arguments", fmt.Errorf("--list cannot be combined with --%s", conflict))
		}
		catalog, err := loadCatalog(listKind, voicebankPath, runtimeConfig)
		if err != nil {
			return err
		}
		if *jsonOutput {
			report.Catalog = catalog
			return nil
		}
		return cliFailure("output_error", writeCatalog(stdout, catalog))
	}
	if voicebankPath == "" {
		return cliFailureHint("invalid_arguments", flagHelp(flag, "voicebank"), errors.New("--voicebank is required"))
	}
	if outPath == "" {
		return cliFailureHint("invalid_arguments", flagHelp(flag, "out"), errors.New("--out is required"))
	}
	if err := validateRanges(flag); err != nil {
		return err
	}
	var textSpecified, readingSpecified, gainSpecified bool
	flag.Visit(func(option *flagpkg.Flag) {
		switch option.Name {
		case "cvvc-transition-gain":
			gainSpecified = true
		case "text":
			textSpecified = true
		case "reading", "kana":
			readingSpecified = true
		}
	})
	if requestFile != "" {
		if conflict := flagOutside(flag, requestTransportFlags); conflict != "" {
			return cliFailureHint("invalid_arguments", requestJSONHint(conflict),
				fmt.Errorf("--request cannot be combined with --%s", conflict))
		}
	}
	if textFile != "" && textSpecified || readingFile != "" && readingSpecified {
		return cliFailureHint("invalid_arguments", "pass the text either as a flag or as a file, not both",
			errors.New("--text-file conflicts with --text; --reading-file conflicts with --reading/--kana"))
	}
	if textFile == "-" && readingFile == "-" {
		return cliFailureHint("invalid_arguments", "read one input from standard input and the other from a file",
			errors.New("only one input can read standard input"))
	}
	if outPath == "-" && (writeText || writeLab) {
		return cliFailureHint("invalid_arguments", "write the WAV to a file to use --write-text or --write-lab",
			errors.New("--write-text and --write-lab require a WAV file path"))
	}
	if outPath == "-" && *jsonOutput {
		return cliFailureHint("invalid_arguments", "write the WAV to a file to use --json",
			errors.New("--json cannot be combined with WAV output to standard output"))
	}
	if textFile != "" {
		var err error
		text, err = readUtteranceFile(textFile, stdin)
		if err != nil {
			return cliFailure("input_error", fmt.Errorf("read text input: %w", err))
		}
	}
	if readingFile != "" {
		var err error
		reading, err = readUtteranceFile(readingFile, stdin)
		if err != nil {
			return cliFailure("input_error", fmt.Errorf("read pronunciation input: %w", err))
		}
	}
	var jsonRequest *entryinput.JSONRequest
	if requestFile != "" {
		var err error
		jsonRequest, err = readRequestFile(requestFile, stdin)
		if err != nil {
			return cliFailure("input_error", fmt.Errorf("read request JSON: %w", err))
		}
		if jsonRequest.VoicebankID != "" {
			return cliFailureHint("invalid_arguments", "select the voicebank with --voicebank",
				errors.New("CLI request cannot select voicebank_id"))
		}
		text, reading = jsonRequest.Text, jsonRequest.ReadingOrKana()
	}
	if reading == "" && text == "" {
		return cliFailureHint("invalid_arguments", flagHelp(flag, "text", "reading", "text-file", "reading-file", "request"),
			errors.New("input text is required"))
	}
	if jsonRequest == nil && text != "" && reading != "" {
		fmt.Fprintln(stderr, "warning: reading takes precedence over text; text is used only for the text sidecar (--write-text)")
	}
	if err := validateUtteranceLength(text, reading); err != nil {
		return err
	}
	requestMethod := method
	if jsonRequest != nil {
		requestMethod = jsonRequest.Method
	}
	if ustxOut != "" && requestMethod == synth.MethodReferenceMatching {
		return cliFailureHint("invalid_arguments", flagHelp(flag, "ustx-out", "method"),
			fmt.Errorf("--ustx-out supports only %s", synth.MethodWaveformSynthesis))
	}
	runtime, err := synth.NewRuntime(runtimeConfig, nil)
	if err != nil {
		return cliFailure("initialization_error", err)
	}
	defer func() { runErr = errors.Join(runErr, cliFailure("shutdown_error", runtime.Close())) }()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	ctx, release, err := runtime.Begin(ctx)
	if err != nil {
		return cliFailure("synthesis_error", err)
	}
	defer release()
	resolver := runtime.Service

	var synthesisRequest synth.Request
	if jsonRequest == nil {
		pitchFactors, err := loadPitchFactors(pitchContourPath, pitchContourCase)
		if err != nil {
			return cliFailure("input_error", err)
		}
		prosodyFeatures, err := loadProsodyFeatures(prosodyFeaturesPath, prosodyFeaturesCase, text, reading)
		if err != nil {
			return cliFailure("input_error", err)
		}
		dictionary, err := loadDictionary(dictionaryPath)
		if err != nil {
			return cliFailure("input_error", err)
		}
		moraDurations, err := loadMoraDurations(moraDurationsPath)
		if err != nil {
			return cliFailure("input_error", err)
		}
		phoneWeights, err := loadPhoneWeights(phoneWeightsPath)
		if err != nil {
			return cliFailure("input_error", err)
		}
		consonantMS, vowelMS, err := loadPhoneLengths(phoneLengthsPath)
		if err != nil {
			return cliFailure("input_error", err)
		}
		request := utautts.Request{
			Text: text, Reading: reading, Language: language, Phonemizer: phonemizer,
			Tone: tone, Color: color, ModelID: prosodyPath, Dictionary: dictionary,
			Method:    method,
			Renderer:  rendererID,
			Resampler: resamplerID,
			Wavtool:   wavtoolID,
			Flags:     utauFlags,
			Options: utautts.Options{
				MoraDurationMS: &moraMS, PauseDurationMS: &pauseMS, ReleaseMS: &releaseMS,
				IntonationStrength: &intonationStrength, ApplyPitch: &applyPitch,
				ContextDuration: &contextDuration, BoundaryTone: &boundaryTone,
				StretchAdapt: &stretchAdapt, PauseContext: &pauseContext,
			},
		}
		var classicOpts render.ClassicOptions
		if info, statErr := os.Stat(resamplerID); statErr == nil && !info.IsDir() {
			classicOpts.ResamplerPath, _ = filepath.Abs(resamplerID)
			request.Resampler = ""
		}
		if info, statErr := os.Stat(wavtoolID); statErr == nil && !info.IsDir() {
			classicOpts.WavtoolPath, _ = filepath.Abs(wavtoolID)
			request.Wavtool = ""
		}
		// 配置、詳細編集、評価用入力は通常の発話要求に含めない。
		synthesisRequest = entryinput.Apply(request, synth.Request{
			VoicebankPath:           voicebankPath,
			Classic:                 classicOpts,
			MoraDurationsMS:         moraDurations,
			PhoneWeights:            phoneWeights,
			ConsonantMS:             consonantMS,
			VowelMS:                 vowelMS,
			LeadingPreutteranceMS:   leadingPreutteranceMS,
			ManualPitchPath:         manualPitchPath,
			ProsodyFeatures:         prosodyFeatures,
			ProsodyPitchOnly:        prosodyPitchOnly,
			PitchFactors:            pitchFactors,
			ContextDurationStrength: contextDurationStrength,
			BoundaryToneStrength:    boundaryToneStrength,
			StretchAdaptStrength:    stretchAdaptStrength,
			PauseContextStrength:    pauseContextStrength,
			CVVCTiming:              cvvcTiming,
			CVVCTransitionGainSet:   gainSpecified,
			CVVCTransitionGain:      cvvcTransitionGain,
			CVVCPreBoundaryFade:     cvvcPreBoundaryFade,
			AliasPolicy:             voicebank.AliasPolicy(aliasPolicy),
			World:                   synth.WorldOptions{TimingWarp: &timingWarp, Microprosody: &microprosody, PronunciationCorrection: &pronunciationCorrection},
		})
	} else {
		synthesisRequest = jsonRequest.InternalRequest()
		synthesisRequest.VoicebankPath = voicebankPath
	}
	if err := contextError(ctx); err != nil {
		return cliFailure("synthesis_error", err)
	}
	resolvedSynthesis, err := resolver.ResolveSynthesis(synthesisRequest)
	if err != nil {
		return cliFailure("invalid_arguments", err)
	}
	resolvedSynthesis.Config.Context = ctx
	output, err := synth.SynthesizeResolved(resolvedSynthesis)
	if err != nil {
		return cliFailure("synthesis_error", err)
	}
	if err := contextError(ctx); err != nil {
		return cliFailure("synthesis_error", err)
	}
	exportText := text
	if exportText == "" {
		exportText = reading
	}
	if outPath != "-" {
		if err := synth.WriteFiles(outPath, output, synth.ExportOptions{
			Text: exportText, WriteText: writeText, WriteLab: writeLab, TextEncoding: textEncoding,
		}); err != nil {
			return cliFailure("output_error", err)
		}
	}
	if planPath != "" {
		data, err := json.MarshalIndent(output.RenderedPlan(), "", "  ")
		if err != nil {
			return cliFailure("output_error", err)
		}
		data = append(data, '\n')
		if err := os.WriteFile(planPath, data, 0o644); err != nil {
			return cliFailure("output_error", err)
		}
	}
	if ustxOut != "" {
		data, err := synth.USTXFromSynthesis(resolvedSynthesis, output)
		if err := contextError(ctx); err != nil {
			return cliFailure("synthesis_error", err)
		}
		if err != nil {
			return cliFailure("output_error", err)
		}
		if err := os.WriteFile(ustxOut, data, 0o644); err != nil {
			return cliFailure("output_error", err)
		}
	}

	if err := contextError(ctx); err != nil {
		return cliFailure("synthesis_error", err)
	}
	for _, line := range output.Logs {
		if strings.HasPrefix(line, "SelectStats ") {
			fmt.Fprintln(stderr, line)
		}
	}
	duration := output.DurationMS / 1000
	summary := stdout
	if outPath == "-" {
		audio := utautts.Audio{SampleRate: output.Audio.SampleRate, Channels: output.Audio.Channels, Samples: output.Audio.Data}
		if err := audio.WriteWAV(stdout); err != nil {
			return cliFailure("output_error", fmt.Errorf("write WAV to standard output: %w", err))
		}
		summary = stderr
	}
	if *jsonOutput {
		report.Result = synthesisReport(outPath, output)
		return nil
	}
	_, err = fmt.Fprintf(summary, "wrote %s (%.2fs, %d Hz, %d units)\n", outPath, duration, output.Audio.SampleRate, len(output.Plan.Units))
	return cliFailure("output_error", err)
}

func flagOutside(flags *flagpkg.FlagSet, allowed map[string]bool) string {
	var conflict string
	flags.Visit(func(option *flagpkg.Flag) {
		if !allowed[option.Name] && conflict == "" {
			conflict = option.Name
		}
	})
	return conflict
}

func loadDictionary(path string) ([]utautts.DictionaryEntry, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var entries []utautts.DictionaryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("decode user dictionary: %w", err)
	}
	for index, entry := range entries {
		if entry.Surface == "" || entry.Reading == "" {
			return nil, fmt.Errorf("dictionary entry %d requires surface and reading", index+1)
		}
	}
	return entries, nil
}

func loadMoraDurations(path string) ([]float64, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var durations []float64
	if err := json.Unmarshal(data, &durations); err == nil {
		return durations, nil
	}
	var value struct {
		MoraDurationsMS []float64 `json:"mora_durations_ms"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("decode mora durations: %w", err)
	}
	return value.MoraDurationsMS, nil
}

func loadPhoneWeights(path string) ([][]float64, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var weights [][]float64
	if err := json.Unmarshal(data, &weights); err == nil {
		return weights, nil
	}
	var value struct {
		PhoneWeights [][]float64 `json:"phone_weights"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, fmt.Errorf("decode phone weights: %w", err)
	}
	return value.PhoneWeights, nil
}

func loadPhoneLengths(path string) ([]float64, []float64, error) {
	if path == "" {
		return nil, nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var value struct {
		ConsonantMS []float64 `json:"consonant_ms"`
		VowelMS     []float64 `json:"vowel_ms"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, nil, fmt.Errorf("decode phone lengths: %w", err)
	}
	return value.ConsonantMS, value.VowelMS, nil
}

func loadProsodyFeatures(path, caseID, text, reading string) ([]prosody.FeatureFrame, error) {
	if path == "" {
		return nil, nil
	}
	corpus, err := prosody.LoadFeatureCorpus(path)
	if err != nil {
		return nil, err
	}
	item, err := corpus.Select(caseID, text, reading)
	if err != nil {
		return nil, fmt.Errorf("select prosody features from %s: %w", path, err)
	}
	return item.Features, nil
}

func loadPitchFactors(path, caseID string) ([]float64, error) {
	if path == "" {
		return nil, nil
	}
	if caseID == "" {
		return nil, fmt.Errorf("--pitch-case is required with --pitch-contours")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var corpus struct {
		Cases []struct {
			ID           string    `json:"id"`
			PitchFactors []float64 `json:"pitch_factors"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &corpus); err != nil {
		return nil, err
	}
	for _, item := range corpus.Cases {
		if item.ID == caseID {
			return item.PitchFactors, nil
		}
	}
	return nil, fmt.Errorf("pitch contour case %q not found in %s", caseID, path)
}

// contextErrorは、期限を過ぎていればctx.Errがまだnilでも期限切れを返す。
// Windowsではタイマーの粒度のため、短い期限が過ぎてもしばらく取り消されない。
func contextError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}
