package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/yh2237/UtauTTS/cmd/tools/training/internal/moraduration"
	"github.com/yh2237/UtauTTS/internal/prosody"
)

func main() {
	dataset := flag.String("dataset", "", "version-1 JSONL with aligned mora duration_ms")
	modelPath := flag.String("model", "", "mora duration model JSON or prosody model JSON with mora_duration")
	split := flag.String("split", "validation", "train, validation, test, or all")
	holdout := flag.Bool("holdout-test", true, "use the same test split rule as training")
	jsonOutput := flag.Bool("json", false, "print JSON")
	flag.Parse()
	if *dataset == "" || *modelPath == "" {
		fmt.Fprintln(os.Stderr, "eval-mora-duration: --dataset and --model are required")
		os.Exit(2)
	}
	model, err := prosody.LoadMoraDurationModel(*modelPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval-mora-duration:", err)
		os.Exit(1)
	}
	records, err := moraduration.LoadRecords(*dataset)
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval-mora-duration:", err)
		os.Exit(1)
	}
	train, validation, test := moraduration.Split(records, *holdout)
	var selected []moraduration.Record
	switch *split {
	case "train":
		selected = train
	case "validation":
		selected = validation
	case "test":
		selected = test
	case "all":
		selected = records
	default:
		fmt.Fprintf(os.Stderr, "eval-mora-duration: unknown split %q\n", *split)
		os.Exit(2)
	}
	if len(selected) == 0 {
		fmt.Fprintf(os.Stderr, "eval-mora-duration: split %q is empty\n", *split)
		os.Exit(1)
	}
	evaluation, err := moraduration.Evaluate(model, selected)
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval-mora-duration:", err)
		os.Exit(1)
	}
	if *jsonOutput {
		data, err := json.MarshalIndent(evaluation, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "eval-mora-duration:", err)
			os.Exit(1)
		}
		fmt.Println(string(data))
		return
	}
	fmt.Printf("records=%d spoken=%d pause=%d\n", evaluation.Records, evaluation.SpokenTokens, evaluation.PauseTokens)
	fmt.Printf("spoken_mae_ms=%.2f baseline_spoken_mae_ms=%.2f\n", evaluation.SpokenMAEMS, evaluation.BaselineSpokenMAEMS)
	fmt.Printf("pause_mae_ms=%.2f baseline_pause_mae_ms=%.2f\n", evaluation.PauseMAEMS, evaluation.BaselinePauseMAEMS)
	fmt.Printf("duration_mae_ms=%.2f baseline_duration_mae_ms=%.2f log_mae=%.4f\n", evaluation.DurationMAEMS, evaluation.BaselineDurationMAEMS, evaluation.LogMAE)
}
