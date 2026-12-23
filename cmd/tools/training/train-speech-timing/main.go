package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const corpus = "Tsukuyomi-chan Corpus Vol.1 (VOICEACTRESS100) + Minnade JSUT Corpus basic5000 BASIC5000_0001-0600, aligned with Montreal Forced Aligner japanese_mfa"

type trainingConfig struct {
	Dataset, Alignments, Corpus, WorldEngine, Cache, Out, Fixture, FeaturesJSON string
	Checkpoint, Resume, Device, TrainingCorpus, Language, F0Teacher             string
	License                                                                     string
	Steps, StopAfter, Valid, Batch, Window, EvalEvery, CheckpointEvery          int
	Seed                                                                        int64
	F0Weight, F0DeltaWeight, EnergyWeight, LR                                   float64
	FeaturesOnly                                                                bool
	F0Head                                                                      bool
	F0Dilations                                                                 []int
	PlanAugment                                                                 bool
	Notices                                                                     noticeFlags
}

func main() {
	var c trainingConfig
	stamp := time.Now().Unix()
	flag.StringVar(&c.Dataset, "dataset", "", "version-1 JSONL with id and audio_path")
	flag.StringVar(&c.Alignments, "alignments", "", "MFA alignment directory")
	flag.StringVar(&c.Corpus, "corpus", "", "token corpus JSONL with phone spans (language-specific vocabulary)")
	flag.StringVar(&c.Language, "language", "ja", "training language for the model id and metadata: ja, en")
	flag.StringVar(&c.WorldEngine, "world-engine", "runtime/utautts-world-engine.dll", "WORLD engine DLL")
	flag.StringVar(&c.Cache, "cache", "out/speech-timing-target/go-features.gob", "Go feature cache")
	flag.StringVar(&c.Out, "out", filepath.Join("out", "speech-timing-target", fmt.Sprintf("go-model-%d.safetensors", stamp)), "new best inference weights path")
	flag.StringVar(&c.Fixture, "fixture", filepath.Join("out", "speech-timing-target", fmt.Sprintf("go-parity-%d.json", stamp)), "new parity fixture path for best weights")
	flag.BoolVar(&c.FeaturesOnly, "features-only", false, "build feature cache and exit")
	flag.BoolVar(&c.F0Head, "f0", false, "add the context-only F0 head (multi-head model)")
	flag.Float64Var(&c.F0Weight, "f0-weight", 1.0, "F0 loss weight for the F0 head")
	flag.Float64Var(&c.F0DeltaWeight, "f0-delta-weight", 0.35, "adjacent frame F0 loss weight")
	flag.Float64Var(&c.EnergyWeight, "energy-weight", 1.0, "energy loss weight for the multi-head model")
	flag.Float64Var(&c.LR, "lr", 0.002, "maximum learning rate for OneCycle")
	flag.StringVar(&c.F0Teacher, "f0-teacher", "", "distillation teacher JSONL (rendered v10 contours in cents)")
	flag.StringVar(&c.FeaturesJSON, "features-json", "", "write first three utterances as JSON for parity inspection")
	flag.IntVar(&c.Steps, "steps", 6000, "total planned updates; keep unchanged when resuming")
	flag.IntVar(&c.Valid, "valid", 30, "validation utterances")
	flag.Int64Var(&c.Seed, "seed", 0, "model, split and sampler seed")
	flag.StringVar(&c.Device, "device", "auto", "auto, cuda, or cpu")
	flag.StringVar(&c.TrainingCorpus, "training-corpus", corpus, "checkpoint corpus description")
	flag.StringVar(&c.License, "license", "MIT License", "license of the trained weights (metadata)")
	flag.Var(&c.Notices, "license-notice", "license notice path (repeatable)")
	flag.StringVar(&c.Checkpoint, "checkpoint", "", "resumable training state (default: out + .training.safetensors)")
	flag.StringVar(&c.Resume, "resume", "", "resume from a training checkpoint, not inference weights")
	flag.IntVar(&c.StopAfter, "stop-after", 0, "stop at this completed update and save training state (0: all planned updates)")
	flag.IntVar(&c.CheckpointEvery, "checkpoint-every", 250, "training checkpoint interval in completed updates")
	flag.IntVar(&c.EvalEvery, "eval-every", 250, "validation interval (also first/final update)")
	flag.IntVar(&c.Batch, "batch-size", 16, "windows per training batch")
	flag.IntVar(&c.Window, "window", 400, "frames per sampled window")
	flag.BoolVar(&c.PlanAugment, "plan-augment", false, "add plan-timed copies (120 ms morae) of the training utterances with per-mora warped F0 targets")
	flag.BoolVar(&f0PositionInput, "f0-position", false, "add sentence-position features (mora/phrase progress, final phrase, final breath group, question) to the F0 branch")
	f0Dilations := flag.String("f0-dilations", "1 2 4 8 1 2 4 8", "dilation schedule of the F0 trunk (space separated); longer schedules see more of the sentence")
	flag.Parse()
	for _, field := range strings.Fields(*f0Dilations) {
		value, err := strconv.Atoi(field)
		if err != nil || value < 1 {
			fmt.Fprintf(os.Stderr, "train-speech-timing: invalid f0 dilation %q\n", field)
			os.Exit(2)
		}
		c.F0Dilations = append(c.F0Dilations, value)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := train(ctx, c); err != nil {
		fmt.Fprintln(os.Stderr, "train-speech-timing:", err)
		os.Exit(1)
	}
}

// f0DilationsOrDefaultは未指定ならメルトランクと同じ既定の並びを返す。
func f0DilationsOrDefault(dilations []int) []int {
	if len(dilations) == 0 {
		return SpeechTimingDilations
	}
	return dilations
}

func dilationText(dilations []int) string {
	dilations = f0DilationsOrDefault(dilations)
	fields := make([]string, len(dilations))
	for index, value := range dilations {
		fields[index] = strconv.Itoa(value)
	}
	return strings.Join(fields, " ")
}

func totalFrames(items []utterance) int {
	n := 0
	for _, x := range items {
		n += x.Frames
	}
	return n
}

func checkpointMetadata(c trainingConfig, score float64, step int, phones string) map[string]string {
	notices := c.Notices
	if len(notices) == 0 {
		notices = noticeFlags{"licenses/TSUKUYOMI-CORPUS.txt", "licenses/MINNADE-JSUT-CORPUS.txt", "licenses/MFA-Japanese-NOTICE.txt"}
	}
	language := strings.ToLower(strings.TrimSpace(c.Language))
	if language == "" || language == "ja-jp" {
		language = "ja"
	}
	modelID, displayName := "speech-timing-target-v1", "Speech Timing Target v1"
	if language != "ja" {
		modelID, displayName = "speech-timing-target-"+language+"-v1", "Speech Timing Target "+language+" v1"
	}
	if c.F0Head {
		modelID, displayName = modelID+"-f0", displayName+" F0"
	}
	if c.F0Teacher != "" {
		modelID, displayName = modelID+"-distill", displayName+" distill"
	}
	meta := map[string]string{"id": modelID, "display_name": displayName, "kind": "timing", "language": language,
		"version": "1", "default_priority": "100", "format": "utautts-speech-timing-tcn-1", "phones": phones,
		"kernel": "5", "dilations": "1 2 4 8 1 2 4 8", "frame_ms": "10.0", "mels": "80",
		"license": c.License, "training_corpus": c.TrainingCorpus, "license_notices": strings.Join(notices, " "),
		"valid_l1": fmt.Sprintf("%.4f", score), "steps": fmt.Sprint(step)}
	if c.F0Head {
		meta["f0"] = "1"
		meta["f0_context"] = fmt.Sprint(f0ContextWidth())
		if f0PositionInput {
			meta["f0_position"] = "1"
		}
		meta["f0_kernel"] = "5"
		meta["f0_dilations"] = dilationText(c.F0Dilations)
		meta["f0_pos"] = strings.Join(posVocab, " ")
		meta["f0_pos_group1"] = strings.Join(posGroup1Vocab, " ")
		meta["energy"] = "1"
	}
	if c.F0Teacher != "" {
		meta["f0_scale"] = "100"
	}
	return meta
}

type noticeFlags []string

func (n *noticeFlags) String() string     { return strings.Join(*n, ",") }
func (n *noticeFlags) Set(s string) error { *n = append(*n, s); return nil }
