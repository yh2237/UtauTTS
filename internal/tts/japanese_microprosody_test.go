package tts

import (
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
)

func TestMicroprosodyFollowsConsonants(t *testing.T) {
	synthesisPlan := &plan.Plan{Units: []plan.Unit{
		{Role: "mora", Mora: "か", NoteStartMS: 100},
		{Role: "mora", Mora: "あ", NoteStartMS: 300},
		{Role: "transition", Mora: "さ", NoteStartMS: 500},
		{Role: "mora", Mora: "さ", NoteStartMS: 500},
	}}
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
