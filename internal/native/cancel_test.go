package native

import (
	"context"
	"testing"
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
