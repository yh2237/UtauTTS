package refspeech

import (
	"context"
	"os"
	"strings"
	"sync"

	"github.com/yh2237/UtauIDX/speechpool"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

func configuredPoolMode() speechpool.PoolMode {
	switch mode := speechpool.PoolMode(strings.TrimSpace(os.Getenv("UTAUTTS_POOL_MODE"))); mode {
	case speechpool.PoolBabbleOnly, speechpool.PoolMerge, speechpool.PoolRawOnly:
		return mode
	default:
		return speechpool.PoolAuto
	}
}

func configuredReversedPool() bool {
	switch strings.TrimSpace(strings.ToLower(os.Getenv("UTAUTTS_REVERSED_POOL"))) {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

type worldPhraseRenderer struct {
	worldPath string
	mu        sync.Mutex
	renderer  *worldrender.Renderer
}

func (r *worldPhraseRenderer) RenderPhrase(ctx context.Context, phrase speechpool.BabblePhrase) ([]float64, error) {
	units := make([]worldrender.Unit, len(phrase.Units))
	for i, unit := range phrase.Units {
		envelope := make([]worldrender.EnvelopePoint, len(unit.Envelope))
		for j, point := range unit.Envelope {
			envelope[j] = worldrender.EnvelopePoint{XMS: point.XMS, Y: point.Y}
		}
		units[i] = worldrender.Unit{
			CacheKey: unit.CacheKey, Source: unit.Source,
			PositionMS: unit.PositionMS, SkipMS: unit.SkipMS, LengthMS: unit.LengthMS,
			FadeInMS: unit.FadeInMS, FadeOutMS: unit.FadeOutMS, OffsetMS: unit.OffsetMS,
			RequiredLengthMS: unit.RequiredLengthMS, ConsonantMS: unit.ConsonantMS,
			CutoffMS: unit.CutoffMS, ConsonantVelocity: unit.ConsonantVelocity,
			Volume: unit.Volume, VolumeSet: true, EnergyFactor: unit.EnergyFactor,
			Envelope: envelope,
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.renderer == nil {
		r.renderer = worldrender.NewRenderer()
	}
	return r.renderer.RenderPhrase(ctx, worldrender.Request{
		WorldEnginePath: r.worldPath,
		Phrase:          worldrender.Phrase{SampleRate: phrase.SampleRate, F0Curve: phrase.F0Curve, Units: units},
	})
}
