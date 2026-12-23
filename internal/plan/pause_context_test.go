package plan

import (
	"math"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

func pauseMorae(kind string, final bool) []linguistics.Mora {
	morae := []linguistics.Mora{{Text: "あ", Vowel: "a"}, {Pause: true, PauseKind: kind}}
	if !final {
		morae = append(morae, linguistics.Mora{Text: "い", Vowel: "i"})
	}
	return morae
}

func TestPauseContextKindOrdering(t *testing.T) {
	context := PauseContext{Enabled: true, Strength: 1}
	factor := func(kind string, final bool) float64 { return context.Factor(pauseMorae(kind, final), 1) }
	comma, period, question, ellipsis := factor(linguistics.PauseKindComma, false), factor(linguistics.PauseKindPeriod, false),
		factor(linguistics.PauseKindQuestion, false), factor(linguistics.PauseKindEllipsis, false)
	if !(comma < period && period < question && question < ellipsis) {
		t.Fatalf("kind ordering = comma:%v period:%v question:%v ellipsis:%v", comma, period, question, ellipsis)
	}
	for _, kind := range []string{linguistics.PauseKindSpace, linguistics.PauseKindBracket, linguistics.PauseKindOther, ""} {
		if got := factor(kind, false); got != period {
			t.Errorf("kind %q factor = %v, want neutral %v", kind, got, period)
		}
	}
	if final := factor(linguistics.PauseKindPeriod, true); final <= period {
		t.Fatalf("utterance final pause was not longer: final=%v nonFinal=%v", final, period)
	}
}

func TestPauseContextInnerFactors(t *testing.T) {
	context := PauseContext{Enabled: true, Inner: map[string]float64{linguistics.PauseKindPeriod: 2}}
	for _, test := range []struct {
		kind  string
		final bool
		want  float64
	}{
		{linguistics.PauseKindPeriod, false, 2},
		{linguistics.PauseKindComma, false, pauseContextCommaFactor},
		{linguistics.PauseKindPeriod, true, pauseContextFinalFactor},
	} {
		if got := context.Factor(pauseMorae(test.kind, test.final), 1); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("%s final=%v factor = %v, want %v", test.kind, test.final, got, test.want)
		}
	}
}

func TestPauseContextStrengthAndDisable(t *testing.T) {
	morae := pauseMorae(linguistics.PauseKindComma, false)
	if got := (PauseContext{Strength: 1}).Factor(morae, 1); got != 1 {
		t.Fatalf("disabled factor = %v, want 1", got)
	}
	if got := (PauseContext{Enabled: true}).Factor(morae, 1); math.Abs(got-pauseContextCommaFactor) > 1e-9 {
		t.Fatalf("zero strength factor = %v, want %v", got, pauseContextCommaFactor)
	}
	if got := (PauseContext{Enabled: true, Strength: -1}).Factor(morae, 1); got != 1 {
		t.Fatalf("negative strength factor = %v, want 1", got)
	}
	half := PauseContext{Enabled: true, Strength: 0.5}.Factor(morae, 1)
	if math.Abs(half-0.85) > 1e-9 {
		t.Fatalf("half strength factor = %v, want 0.85", half)
	}
	capped := PauseContext{Enabled: true, Strength: 5}.Factor(pauseMorae(linguistics.PauseKindEllipsis, false), 1)
	limit := PauseContext{Enabled: true, Strength: pauseContextMaxStrength}.Factor(pauseMorae(linguistics.PauseKindEllipsis, false), 1)
	if math.Abs(capped-limit) > 1e-9 {
		t.Fatalf("strength clamp = %v, want %v", capped, limit)
	}
}

func TestBuildPauseContext(t *testing.T) {
	bank := &voicebank.Bank{Root: "bank"}
	morae := pauseMorae(linguistics.PauseKindComma, false)
	selections := []voicebank.Selection{
		{Position: 0, Mora: morae[0], Alias: "あ", Entry: oto.Entry{Filename: "a.wav"}},
		{Position: 2, Mora: morae[2], Alias: "い", Entry: oto.Entry{Filename: "i.wav"}},
	}
	for _, test := range []struct {
		name        string
		manual      []float64
		predictions []prosody.Prediction
		want        float64
	}{
		{"comma", nil, nil, 100 + 200*pauseContextCommaFactor},
		{"manual duration wins", []float64{0, 500, 0}, nil, 600},
		{"prediction wins", nil, []prosody.Prediction{{}, {DurationMS: 333}, {}}, 433},
	} {
		got, err := Build(bank, "あ、い", morae, selections, Config{
			MoraDurationMS: 100, PauseDurationMS: 200, PauseContext: PauseContext{Enabled: true, Strength: 1},
			MoraDurationsMS: test.manual, Predictions: test.predictions,
		})
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if start := got.Units[1].NoteStartMS; math.Abs(start-test.want) > 1e-9 {
			t.Errorf("%s: note after the pause starts at %v, want %v", test.name, start, test.want)
		}
	}
}
