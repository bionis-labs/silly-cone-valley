package deadline

import (
	"context"
	"time"
)

type After func(d time.Duration) <-chan time.Time

func Within(ctx context.Context, after After, d time.Duration, cause error) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	expired := after(d)
	go func() {
		select {
		case <-expired:
			cancel(cause)
		case <-ctx.Done():
		}
	}()
	return ctx, func() { cancel(context.Canceled) }
}
