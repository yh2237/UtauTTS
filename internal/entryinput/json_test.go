package entryinput

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yh2237/UtauTTS/internal/synth"
)

type jsonTestVoicebankResolver struct{}

func (jsonTestVoicebankResolver) Resolve(string) (string, bool) { return "voicebank", true }

func TestJSONRequestPreservesSynthesisFields(t *testing.T) {
	const method = "waveform-synthesis"
	raw := `{"text":"hello","language":"en","voicebank_id":"bank","method":"` + method + `","apply_pitch":false,"intonation_strength":0,` +
		`"renderer":"classic","resampler":"moresampler/moresampler.exe","wavtool":"convergence","flags":"g-5Mt+15"}`
	var request JSONRequest
	if err := json.Unmarshal([]byte(raw), &request); err != nil {
		t.Fatal(err)
	}
	input := request.InternalRequest()
	if input.Method != method || input.Language != "en" || input.VoicebankID != "bank" || input.Text != "hello" {
		t.Errorf("shared request fields were lost: %+v", input)
	}
	if input.ApplyPitch || input.IntonationStrength != 0 {
		t.Fatalf("explicit settings were replaced by defaults: %+v", input)
	}
	if input.Renderer != "classic" || input.Resampler != "moresampler/moresampler.exe" || input.Wavtool != "convergence" || input.Flags != "g-5Mt+15" {
		t.Fatalf("renderer/flags fields lost: %+v", input)
	}
	var empty JSONRequest
	if err := json.Unmarshal([]byte(`{"text":"hello"}`), &empty); err != nil {
		t.Fatal(err)
	}
	if got := empty.InternalRequest().Method; got != "" {
		t.Errorf("unspecified method became %q", got)
	}
}

func TestJSONRequestReleaseDefaults(t *testing.T) {
	service := synth.NewService(nil, "", "", jsonTestVoicebankResolver{})
	for _, test := range []struct {
		name, raw string
		want      float64
		wantSet   bool
	}{
		{"omitted", `{"kana":"あ","method":"waveform-synthesis","language":"ja","voicebank_id":"bank"}`, synth.DefaultReleaseMS, false},
		{"explicit zero", `{"kana":"あ","method":"waveform-synthesis","language":"ja","voicebank_id":"bank","release_ms":0,"release_set":true}`, 0, true},
		{"explicit value", `{"kana":"あ","method":"waveform-synthesis","language":"ja","voicebank_id":"bank","release_ms":35,"release_set":true}`, 35, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var request JSONRequest
			if err := json.Unmarshal([]byte(test.raw), &request); err != nil {
				t.Fatal(err)
			}
			resolved, err := service.ResolveSynthesis(request.InternalRequest())
			if err != nil {
				t.Fatal(err)
			}
			if resolved.Config.ReleaseMS != test.want || resolved.Config.ReleaseSet != test.wantSet {
				t.Fatalf("resolved release = %v (set %v), want %v (set %v)", resolved.Config.ReleaseMS, resolved.Config.ReleaseSet, test.want, test.wantSet)
			}
		})
	}
}

func TestJSONRequestRejectsUnknownFields(t *testing.T) {
	var request JSONRequest
	if err := json.Unmarshal([]byte(`{"text":"あ","diffsinger_steps":20}`), &request); err == nil {
		t.Fatal("removed field was accepted")
	}
}

func TestRequestFieldsAreSharedAcrossDecoders(t *testing.T) {
	for _, raw := range []string{
		"{}",
		`{"kana":"あ","pause_duration_ms":0,"apply_pitch":false,"boundary_tone":false,"stretch_adapt":false,"pause_context":false,"release_ms":0,"release_set":true}`,
		`{"text":"cat","reading":"K AE T","kana":"ignored","dictionary":[{"surface":"cat","reading":"K AE T"}],"settings":{"microprosody":false},"mora_durations_ms":[80],"context_duration_strength":0.2,"flags":"g1"}`,
	} {
		var strict JSONRequest
		fields := DefaultFields()
		if err := json.Unmarshal([]byte(raw), &strict); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(strict.Fields, fields) {
			t.Fatalf("different defaults: %s", raw)
		}
		got := strict.InternalRequest()
		if !got.PauseDurationSet || got.Reading != fields.ReadingOrKana() || got.Kana != "" {
			t.Fatalf("request normalization: %+v", got)
		}
		if raw == "{}" {
			want := synth.DefaultRequest()
			want.PauseDurationSet = true
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("defaults: %+v, want %+v", got, want)
			}
		}
	}
}

func TestJSONRequestRejectsInternalAndNativeFields(t *testing.T) {
	for _, field := range []string{"voicebank_path", "manual_pitch_path", "prosody_features", "output_path", "request_id", "world", "classic", "pause_duration_set"} {
		var request JSONRequest
		if err := json.Unmarshal([]byte(`{"`+field+`":null}`), &request); err == nil {
			t.Errorf("accepted %s", field)
		}
	}
}
