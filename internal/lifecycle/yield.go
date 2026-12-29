package lifecycle

import "context"

type yieldKey struct{}

func WithYield(ctx context.Context, yield func()) context.Context {
	if yield == nil {
		return ctx
	}
	return context.WithValue(ctx, yieldKey{}, yield)
}

func Err(ctx context.Context) error {
	if yield, ok := ctx.Value(yieldKey{}).(func()); ok {
		yield()
	}
	return ctx.Err()
}
