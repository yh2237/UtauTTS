package tts

import "testing"

func TestSynthesizeProsodicContourSuperposition(t *testing.T) {
	phrases := []prosodicPhrase{
		{
			StartMS:        0,
			EndMS:          600,
			DeclStartCents: 60,
			DeclEndCents:   -60,
			Accents: []prosodicAccent{
				{CenterMS: 200, AmpCents: 120, SigmaMS: 80},
			},
			MicroEvents: []prosodicMicroEvent{
				{StartMS: 100, AmpCents: 30, DecayMS: 30},
			},
			BoundaryKind:  prosodicBoundaryFall,
			BoundaryStart: 400,
			BoundaryDelta: -140,
		},
	}
	curve := synthesizeProsodicContour(phrases, 650)
	if curve == nil || len(curve.Cents) < 60 {
		t.Fatalf("unexpected curve: %+v", curve)
	}
	peak := curve.Cents[20]
	end := curve.Cents[60]
	if peak <= 120 {
		t.Fatalf("accent peak at 200ms = %.1fc, want > 120", peak)
	}
	if end >= -150 {
		t.Fatalf("declarative end at 600ms = %.1fc, want < -150", end)
	}
	if curve.Cents[len(curve.Cents)-1] != end {
		t.Fatalf("trailing frame = %.1fc, want held %.1fc", curve.Cents[len(curve.Cents)-1], end)
	}
}
