package world

import (
	"context"
	"fmt"
	"time"

	"github.com/yh2237/UtauTTS/internal/worldrender"
)

// WORLDは同じプロセスで動かし、読み込んだエンジンと分析結果を合成間で使い回す。そのため同時には1つだけ合成する。
var (
	worldRenderer = worldrender.NewRenderer()
	worldGate     = make(chan struct{}, 1)
)

func useWorld(ctx context.Context, work func(context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	select {
	case worldGate <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("WORLD render canceled: %w", ctx.Err())
	}
	defer func() { <-worldGate }()
	err := ctx.Err()
	if err == nil {
		err = work(ctx)
	}
	if err == nil {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("WORLD render canceled: %w", ctxErr)
	}
	return fmt.Errorf("WORLD render failed: %w", err)
}
