package tts

import (
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/render"
)

func TestMicroprosodyFollowsConsonants(t *testing.T) {
	synthesisPlan := &plan.Plan{
		Morae:       []linguistics.Mora{{Text: "か"}, {Text: "あ"}, {Text: "さ"}},
		MoraTimings: []prosody.MoraTiming{{StartMS: 100}, {StartMS: 300}, {StartMS: 500}},
	}
	want := []render.PitchDetail{
		{StartMS: 80, Cents: microprosodyTemplates["voiceless_stop"]},
		{StartMS: 480, Cents: microprosodyTemplates["voiceless_fricative"]},
	}
	if got := (japaneseProfile{}).PitchDetails(Config{Microprosody: true}, synthesisPlan); !reflect.DeepEqual(got, want) {
		t.Fatalf("details = %+v, want %+v", got, want)
	}
	if got := (japaneseProfile{}).PitchDetails(Config{}, synthesisPlan); got != nil {
		t.Fatalf("disabled microprosody returned %+v", got)
	}
}
