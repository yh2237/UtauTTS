package tts

import (
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/yh2237/UtauTTS/internal/lifecycle"
	"github.com/yh2237/UtauTTS/internal/render"
)

func TestUnifiedProsodyCacheSharesPreviewWithoutMutation(t *testing.T) {
	planned, _ := unifiedProsodyFixture(t)
	head, features, synthesisPlan := planned.prosody.F0Head, planned.features, planned.plan
	scope := lifecycle.New()
	t.Cleanup(func() { _ = scope.Close() })
	ctx := scope.Bind(context.Background())
	timings := synthesisPlan.MoraTimings
	duration := synthesisPlan.DurationMS + 20
	preview := predictUnifiedProsody(ctx, head, features, timings, duration, synthesisPlan, false)
	full := predictUnifiedProsody(ctx, head, features, timings, duration, synthesisPlan, false)
	if preview == nil || !reflect.DeepEqual(preview, full) {
		t.Fatal("preview and synthesis predictions differ")
	}
	cache, err := cacheFor(ctx)
	if err != nil || len(cache.unified) != 1 {
		t.Fatalf("cache entries=%d, err=%v", len(cache.unified), err)
	}
	full.Cents[0] = 999
	again := predictUnifiedProsody(ctx, head, features, timings, duration, synthesisPlan, false)
	if !reflect.DeepEqual(again, preview) {
		t.Fatal("caller mutated cached prediction")
	}
	features[0]["accent_high"] = 1
	predictUnifiedProsody(ctx, head, features, timings, duration, synthesisPlan, false)
	if len(cache.unified) != 2 {
		t.Fatal("changed accent reused prediction")
	}
	copyOfHead := *head
	predictUnifiedProsody(ctx, &copyOfHead, features, timings, duration, synthesisPlan, false)
	if len(cache.unified) != 3 {
		t.Fatal("changed model reused prediction")
	}
	cache.Lock()
	cache.forgetUnifiedModelLocked(head)
	cache.Unlock()
	if len(cache.unified) != 1 {
		t.Fatal("old model predictions retained")
	}
	cache.clear()
	if len(cache.unified) != 0 || cache.unifiedBytes != 0 {
		t.Fatal("cache not cleared")
	}
}

func TestUnifiedProsodyCacheKeyTracksTimingAndMask(t *testing.T) {
	planned, _ := unifiedProsodyFixture(t)
	head, features, synthesisPlan := planned.prosody.F0Head, planned.features, planned.plan
	timings := synthesisPlan.MoraTimings
	ids, cont, speech, err := unifiedProsodyContext(head, features, timings, 680, synthesisPlan, false)
	if err != nil {
		t.Fatal(err)
	}
	key := unifiedProsodyKey(head, ids, cont, speech)
	cont[0][1] += .1
	if key == unifiedProsodyKey(head, ids, cont, speech) {
		t.Fatal("length not included")
	}
	cont[0][1] -= .1
	key = unifiedProsodyKey(head, ids, cont, speech)
	ids[0][0]++
	if key == unifiedProsodyKey(head, ids, cont, speech) {
		t.Fatal("phone not included")
	}
	ids[0][0]--
	speech[0] = !speech[0]
	if key == unifiedProsodyKey(head, ids, cont, speech) {
		t.Fatal("mask not included")
	}
}

func TestUnifiedProsodyCacheLimits(t *testing.T) {
	for _, frames := range []int{1, 200000} {
		cache := newSynthesisCache()
		prediction := &render.PitchCurve{Cents: make([]float64, frames)}
		for i := 0; i <= maxProsodyCacheEntries; i++ {
			key := unifiedProsodyCacheKey{inputs: [32]byte{byte(i)}}
			cache.storeUnified(key, prediction)
		}
		if len(cache.unified) > maxProsodyCacheEntries || cache.unifiedBytes > maxUnifiedProsodyCacheBytes {
			t.Fatal("cache exceeds limit")
		}
		if _, ok := cache.unified[unifiedProsodyCacheKey{}]; ok {
			t.Fatal("oldest entry retained")
		}
	}
}

func TestUnifiedProsodyCacheConcurrentPredictions(t *testing.T) {
	planned, _ := unifiedProsodyFixture(t)
	head, features, synthesisPlan := planned.prosody.F0Head, planned.features, planned.plan
	scope := lifecycle.New()
	t.Cleanup(func() { _ = scope.Close() })
	ctx := scope.Bind(context.Background())
	timings := synthesisPlan.MoraTimings
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			prediction := predictUnifiedProsody(ctx, head, features, timings, 680, synthesisPlan, false)
			if prediction == nil {
				t.Error("prediction failed")
				return
			}
			prediction.Cents[0]++
		}()
	}
	wg.Wait()
	cache, err := cacheFor(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cache.unified) != 1 {
		t.Fatalf("entries=%d", len(cache.unified))
	}
}
