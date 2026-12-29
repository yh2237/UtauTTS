package native

import (
	"context"
	"errors"
	"testing"

	"github.com/yh2237/UtauTTS/internal/lifecycle"
)

func TestCancelSynthesisStopsRunningCalls(t *testing.T) {
	engine := &Engine{ctx: context.Background()}
	engine.cancelSynthesis()

	first, endFirst := engine.beginSynthesis()
	second, endSecond := engine.beginSynthesis()
	endFirst()
	if first.Err() == nil {
		t.Fatal("finished synthesis kept its context")
	}
	engine.cancelSynthesis()
	if second.Err() == nil {
		t.Fatal("synthesis that outlived an earlier one was not canceled")
	}
	endSecond()

	next, endNext := engine.beginSynthesis()
	defer endNext()
	if next.Err() != nil {
		t.Fatal("cancellation leaked into the next synthesis")
	}
}

func TestSynthesisYieldsBeforeCheckingCancellation(t *testing.T) {
	engine := &Engine{ctx: context.Background()}
	engine.config.Yield = engine.cancelSynthesis
	ctx, end := engine.beginSynthesis()
	defer end()
	scoped, release, err := lifecycle.New().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if !errors.Is(lifecycle.Err(scoped), context.Canceled) {
		t.Fatal("cancellation requested during a yield was not seen")
	}
}
