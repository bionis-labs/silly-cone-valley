package deadline_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/deadline"
)

var errSlow = errors.New("too slow")

func TestWithin_TheContextEndsWithTheCauseWhenTheInjectedTimerFiresAndNotBefore(t *testing.T) {
	expire := make(chan time.Time, 1)
	var asked time.Duration
	ctx, cancel := deadline.Within(t.Context(), func(d time.Duration) <-chan time.Time { asked = d; return expire }, time.Minute, errSlow)
	defer cancel()

	require.NoError(t, ctx.Err())
	expire <- time.Time{}

	eventually.Until(t, func() bool { return ctx.Err() != nil }, time.Minute, time.Millisecond, "the timer ends the context")
	require.Equal(t, time.Minute, asked)
	require.ErrorIs(t, context.Cause(ctx), errSlow)
}

func TestWithin_CancelEndsTheContextAsCanceledAndTheParentEndsItToo(t *testing.T) {
	never := make(chan time.Time)
	after := func(time.Duration) <-chan time.Time { return never }
	ctx, cancel := deadline.Within(t.Context(), after, time.Hour, errSlow)

	cancel()

	require.ErrorIs(t, context.Cause(ctx), context.Canceled)
	parent, stop := context.WithCancel(t.Context())
	child, release := deadline.Within(parent, after, time.Hour, errSlow)
	defer release()
	stop()
	require.ErrorIs(t, child.Err(), context.Canceled)
}
