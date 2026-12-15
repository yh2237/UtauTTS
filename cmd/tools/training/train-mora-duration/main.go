package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yh2237/UtauTTS/cmd/tools/internal/toolutil"
	"github.com/yh2237/UtauTTS/cmd/tools/training/internal/moraduration"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/gograd/autograd"
	"github.com/yh2237/gograd/tensor"
)

type config struct {
	dataset, out, baseModel, modelOut string
	id, description, license, corpus  string
	epochs, hidden, batch             int
	seed                              int64
	lr                                float64
	dilations                         []int
	holdout                           bool
}

type durationNet struct {
	Module    autograd.Module
	Input     *autograd.LinearLayer
	Blocks    []*autograd.Conv1dLayer
	Norms     []*autograd.LayerNormLayer
	Output    *autograd.LinearLayer
	Hidden    int
	Kernel    int
	Dilations []int
}

func newDurationNet(inputDim, hidden, kernel int, dilations []int, device tensor.Device, seed int64) (*durationNet, error) {
	rng := rand.New(rand.NewSource(seed))
	input, err := autograd.NewLinearLayer(inputDim, hidden, device, rng)
	if err != nil {
		return nil, err
	}
	net := &durationNet{Input: input, Hidden: hidden, Kernel: kernel, Dilations: append([]int(nil), dilations...)}
	net.Module.Children = append(net.Module.Children, autograd.NamedModule{Name: "input", Module: input.StateModule()})
	for index, dilation := range dilations {
		block, err := autograd.NewConv1dLayer(hidden, hidden, kernel, dilation, device, rng)
		if err != nil {
			return nil, err
		}
		norm, err := autograd.NewLayerNormLayer(hidden, 1e-5, device)
		if err != nil {
			return nil, err
		}
		net.Blocks = append(net.Blocks, block)
		net.Norms = append(net.Norms, norm)
		net.Module.Children = append(net.Module.Children,
			autograd.NamedModule{Name: fmt.Sprintf("blocks.%d", index), Module: block.StateModule()},
			autograd.NamedModule{Name: fmt.Sprintf("norms.%d", index), Module: norm.StateModule()},
		)
	}
	output, err := autograd.NewLinearLayer(hidden, 1, device, rng)
	if err != nil {
		return nil, err
	}
	net.Output = output
	net.Module.Children = append(net.Module.Children, autograd.NamedModule{Name: "output", Module: output.StateModule()})
	return net, nil
}

func (m *durationNet) forward(x *autograd.Tensor) *autograd.Tensor {
	h := autograd.GELU(m.Input.Forward(x), false)
	for index := range m.Blocks {
		y := m.Blocks[index].Forward(h)
		y = m.Norms[index].Forward(y)
		y = autograd.GELU(y, false)
		h = autograd.Add(h, y)
	}
	return m.Output.Forward(h)
}

func parseDilations(value string) ([]int, error) {
	var result []int
	for _, field := range strings.Split(value, ",") {
		value := strings.TrimSpace(field)
		if value == "" {
			continue
		}
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 {
			return nil, fmt.Errorf("invalid dilation %q", field)
		}
		result = append(result, number)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("at least one dilation is required")
	}
	return result, nil
}

func parseFlags() config {
	var c config
	var dilationText string
	flag.StringVar(&c.dataset, "dataset", "", "version-1 JSONL with aligned mora duration_ms")
	flag.StringVar(&c.out, "out", "", "new mora duration model JSON under out/")
	flag.StringVar(&c.baseModel, "base-model", "", "optional prosody model JSON to attach mora_duration to")
	flag.StringVar(&c.modelOut, "model-out", "", "new prosody model JSON under out/ when --base-model is set")
	flag.StringVar(&c.id, "id", "", "model id")
	flag.StringVar(&c.description, "description", "", "model description")
	flag.StringVar(&c.license, "license", "MIT License", "model license")
	flag.StringVar(&c.corpus, "training-corpus", "", "training corpus provenance")
	flag.IntVar(&c.epochs, "epochs", 60, "training epochs")
	flag.IntVar(&c.hidden, "hidden", 32, "hidden width")
	flag.IntVar(&c.batch, "batch-size", 16, "utterances per batch")
	flag.Int64Var(&c.seed, "seed", 1, "random seed")
	flag.Float64Var(&c.lr, "learning-rate", 0.003, "AdamW learning rate")
	flag.StringVar(&dilationText, "dilations", "1,2,4,8", "comma-separated dilation schedule")
	flag.BoolVar(&c.holdout, "holdout-test", true, "reserve hash(id) modulo 10 == 1 for test")
	flag.Parse()
	dilations, err := parseDilations(dilationText)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(2)
	}
	c.dilations = dilations
	return c
}

func buildBatch(examples []moraduration.Example, indices []int, vocabulary prosody.DurationVocabulary, inputDim int, device tensor.Device) (*autograd.Tensor, *autograd.Tensor, *autograd.Tensor, error) {
	batch := len(indices)
	maxTokens := 0
	for _, index := range indices {
		maxTokens = max(maxTokens, len(examples[index].Input.Morae))
	}
	features := make([]float32, batch*maxTokens*inputDim)
	targets := make([]float32, batch*maxTokens)
	weights := make([]float32, batch*maxTokens)
	for row, index := range indices {
		example := examples[index]
		tokens := len(example.Input.Morae)
		for token := 0; token < tokens; token++ {
			vector := prosody.BuildDurationFeatures(vocabulary, example.Input, token)
			copy(features[(row*maxTokens+token)*inputDim:], vector)
			offset := row*maxTokens + token
			targets[offset] = float32(example.Targets[token])
			if example.Mask[token] {
				weights[offset] = 1
			}
		}
	}
	x, err := autograd.New(features, []int{batch, maxTokens, inputDim}, device, false)
	if err != nil {
		return nil, nil, nil, err
	}
	y, err := autograd.New(targets, []int{batch, maxTokens, 1}, device, false)
	if err != nil {
		x.Close()
		return nil, nil, nil, err
	}
	w, err := autograd.New(weights, []int{batch, maxTokens, 1}, device, false)
	if err != nil {
		x.Close()
		y.Close()
		return nil, nil, nil, err
	}
	return x, y, w, nil
}

func float64s(values []float32) []float64 {
	result := make([]float64, len(values))
	for index, value := range values {
		result[index] = float64(value)
	}
	return result
}

func exportModel(net *durationNet, vocabulary prosody.DurationVocabulary, c config) (*prosody.MoraDurationModel, error) {
	state := net.Module.StateDict()
	needed := func(name string) ([]float32, error) {
		value, ok := state[name]
		if !ok {
			return nil, fmt.Errorf("missing state %s", name)
		}
		return value, nil
	}
	inputWeight, err := needed("input.weight")
	if err != nil {
		return nil, err
	}
	inputBias, err := needed("input.bias")
	if err != nil {
		return nil, err
	}
	outputWeight, err := needed("output.weight")
	if err != nil {
		return nil, err
	}
	outputBias, err := needed("output.bias")
	if err != nil {
		return nil, err
	}
	blocks := make([]prosody.MoraDurationBlock, len(c.dilations))
	for index, dilation := range c.dilations {
		weight, err := needed(fmt.Sprintf("blocks.%d.weight", index))
		if err != nil {
			return nil, err
		}
		bias, err := needed(fmt.Sprintf("blocks.%d.bias", index))
		if err != nil {
			return nil, err
		}
		normWeight, err := needed(fmt.Sprintf("norms.%d.weight", index))
		if err != nil {
			return nil, err
		}
		normBias, err := needed(fmt.Sprintf("norms.%d.bias", index))
		if err != nil {
			return nil, err
		}
		blocks[index] = prosody.MoraDurationBlock{
			Dilation: dilation, Weight: float64s(weight), Bias: float64s(bias),
			NormWeight: float64s(normWeight), NormBias: float64s(normBias),
		}
	}
	model := &prosody.MoraDurationModel{
		Format: prosody.MoraDurationFormatV1, Version: prosody.MoraDurationVersion,
		ID: c.id, Description: c.description, License: c.license,
		Vocabulary: vocabulary, Hidden: net.Hidden, Kernel: net.Kernel, Blocks: blocks,
		InputWeight: float64s(inputWeight), InputBias: float64s(inputBias),
		NormEps: 1e-5, OutputWeight: float64s(outputWeight), OutputBias: float64(outputBias[0]),
		MaxLogFactor: math.Log(3),
	}
	if err := model.Validate(); err != nil {
		return nil, err
	}
	return model, nil
}

func validateOutputPaths(c config) error {
	if c.dataset == "" || c.out == "" {
		return fmt.Errorf("--dataset and --out are required")
	}
	if !toolutil.UnderOutChild(c.out) {
		return fmt.Errorf("--out must be under out/")
	}
	if _, err := os.Stat(c.out); err == nil {
		return fmt.Errorf("refusing to overwrite %s", c.out)
	}
	if c.baseModel != "" {
		if c.modelOut == "" {
			return fmt.Errorf("--model-out is required with --base-model")
		}
		if !toolutil.UnderOutChild(c.modelOut) {
			return fmt.Errorf("--model-out must be under out/")
		}
		if _, err := os.Stat(c.modelOut); err == nil {
			return fmt.Errorf("refusing to overwrite %s", c.modelOut)
		}
	}
	if c.epochs < 1 || c.hidden < 1 || c.batch < 1 || c.lr <= 0 || math.IsNaN(c.lr) || math.IsInf(c.lr, 0) {
		return fmt.Errorf("invalid training parameters")
	}
	return nil
}

func writeJSON(path string, value any, indent bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var data []byte
	var err error
	if indent {
		data, err = json.MarshalIndent(value, "", "  ")
	} else {
		data, err = json.Marshal(value)
	}
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func mergeDurationModel(basePath, outPath string, model *prosody.MoraDurationModel) error {
	data, err := os.ReadFile(basePath)
	if err != nil {
		return err
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	encoded, err := json.Marshal(model)
	if err != nil {
		return err
	}
	root["mora_duration"] = encoded
	return writeJSON(outPath, root, false)
}

func main() {
	c := parseFlags()
	if err := validateOutputPaths(c); err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(2)
	}
	datasetSHA, err := moraduration.DatasetSHA256(c.dataset)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	records, err := moraduration.LoadRecords(c.dataset)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	trainRecords, validRecords, testRecords := moraduration.Split(records, c.holdout)
	if len(trainRecords) == 0 || len(validRecords) == 0 {
		fmt.Fprintln(os.Stderr, "train-mora-duration: empty train or validation split")
		os.Exit(1)
	}
	vocabulary, err := moraduration.BuildVocabulary(trainRecords)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	examples := make([]moraduration.Example, len(trainRecords))
	for index, record := range trainRecords {
		example, err := moraduration.BuildExample(record)
		if err != nil {
			fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
			os.Exit(1)
		}
		examples[index] = example
	}
	inputDim := prosody.DurationFeatureDimension(vocabulary)
	device, err := toolutil.ResolveDevice("cpu")
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	net, err := newDurationNet(inputDim, c.hidden, 3, c.dilations, device, c.seed)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	params := net.Module.NamedParameters()
	opt := autograd.NewAdamW(params, float32(c.lr), 1e-5)
	rng := rand.New(rand.NewSource(c.seed))
	var bestState map[string][]float32
	bestMAE := math.Inf(1)
	bestEpoch := 0
	history := make([]map[string]any, 0, c.epochs)
	totalTokens := 0
	for _, example := range examples {
		totalTokens += len(example.Input.Morae)
	}
	for epoch := 0; epoch < c.epochs; epoch++ {
		order := rng.Perm(len(examples))
		lossSum := 0.0
		steps := 0
		for offset := 0; offset < len(order); offset += c.batch {
			end := min(len(order), offset+c.batch)
			indices := order[offset:end]
			x, y, w, err := buildBatch(examples, indices, vocabulary, inputDim, device)
			if err != nil {
				fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
				os.Exit(1)
			}
			opt.ZeroGrad()
			pred := net.forward(x)
			loss := autograd.SmoothL1Loss(pred, y, autograd.LossOptions{Weight: w})
			value, err := loss.ToHost()
			if err != nil {
				fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
				os.Exit(1)
			}
			if err := loss.Backward(); err != nil {
				fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
				os.Exit(1)
			}
			autograd.ClipGradNorm(params, 1)
			opt.Step()
			lossSum += float64(value[0])
			steps++
			loss.ReleaseGraph()
			x.Close()
			y.Close()
			w.Close()
		}
		candidate, err := exportModel(net, vocabulary, c)
		if err != nil {
			fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
			os.Exit(1)
		}
		validation, err := moraduration.Evaluate(candidate, validRecords)
		if err != nil {
			fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
			os.Exit(1)
		}
		history = append(history, map[string]any{"epoch": epoch + 1, "loss": lossSum / float64(max(1, steps)), "validation_mae_ms": validation.DurationMAEMS})
		if validation.DurationMAEMS < bestMAE {
			bestMAE = validation.DurationMAEMS
			bestEpoch = epoch + 1
			bestState = net.Module.StateDict()
		}
		if (epoch+1)%5 == 0 || epoch+1 == c.epochs {
			fmt.Printf("epoch %02d/%d loss=%.5f validation=%.2fms baseline=%.2fms best=%d\n",
				epoch+1, c.epochs, lossSum/float64(max(1, steps)), validation.DurationMAEMS, validation.BaselineDurationMAEMS, bestEpoch)
		}
	}
	if bestState == nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration: training produced no checkpoint")
		os.Exit(1)
	}
	if err := net.Module.LoadStateDict(bestState); err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	model, err := exportModel(net, vocabulary, c)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	validation, err := moraduration.Evaluate(model, validRecords)
	if err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	var testEvaluation *moraduration.Evaluation
	if len(testRecords) > 0 {
		value, err := moraduration.Evaluate(model, testRecords)
		if err != nil {
			fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
			os.Exit(1)
		}
		testEvaluation = &value
	}
	model.Metrics = &prosody.MoraDurationMetrics{
		Records: validation.Records, SpokenTokens: validation.SpokenTokens, PauseTokens: validation.PauseTokens,
		SpokenMAEMS: validation.SpokenMAEMS, BaselineMAEMS: validation.BaselineSpokenMAEMS,
		PauseMAEMS: validation.PauseMAEMS, PauseBaselineMAEMS: validation.BaselinePauseMAEMS,
		DurationMAEMS: validation.DurationMAEMS, BaselineDurationMAEMS: validation.BaselineDurationMAEMS,
		LogMAE: validation.LogMAE,
	}
	model.Training = map[string]any{
		"dataset_sha256": datasetSHA, "records": len(records), "train_records": len(trainRecords),
		"validation_records": len(validRecords), "test_records": len(testRecords), "tokens": totalTokens,
		"epochs": c.epochs, "hidden": c.hidden, "kernel": 3, "dilations": c.dilations,
		"batch_size": c.batch, "learning_rate": c.lr, "seed": c.seed,
		"best_epoch": bestEpoch, "best_validation_mae_ms": bestMAE,
		"validation": validation, "test": testEvaluation, "history": history,
	}
	if c.corpus != "" {
		model.Provenance = &prosody.ModelProvenance{TrainingCorpus: c.corpus}
	}
	if c.description == "" {
		model.Description = "Learned contextual mora duration model"
	}
	if err := model.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	if err := writeJSON(c.out, model, true); err != nil {
		fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
		os.Exit(1)
	}
	if c.baseModel != "" {
		if err := mergeDurationModel(c.baseModel, c.modelOut, model); err != nil {
			fmt.Fprintln(os.Stderr, "train-mora-duration:", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s and %s\n", c.out, c.modelOut)
	} else {
		fmt.Printf("wrote %s\n", c.out)
	}
	data, _ := json.MarshalIndent(map[string]any{
		"validation": validation, "test": testEvaluation, "best_epoch": bestEpoch,
	}, "", "  ")
	fmt.Println(string(data))
}
