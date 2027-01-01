package synth

import (
	"errors"
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/plugin"
)

// TestResolveModelRejectsRetiredIDは、引退したモデルの指定をエラーにすることを確かめる。
func TestResolveModelRejectsRetiredID(t *testing.T) {
	if got := RetiredModelIDs()["frame-intonation-tcn-v10"]; got != "frame-intonation-tcn-v12" {
		t.Fatalf("replacement = %q", got)
	}
	service := NewService(&plugin.Catalog{}, "", "", nil)
	_, err := service.ResolveModel("frame-intonation-tcn-v10")
	if err == nil {
		t.Fatal("a retired model id was accepted")
	}
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "frame-intonation-tcn-v12") {
		t.Fatalf("error should name the replacement: %v", err)
	}
}
