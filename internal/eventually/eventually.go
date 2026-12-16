package eventually

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const settleGrace = time.Second

type outcome struct {
	value    bool
	finished bool
	panicked any
	timedOut bool
	didPanic bool
}

func attempt(condition func() bool, within time.Duration) outcome {
	answer := make(chan outcome, 1)
	go func() {
		var out outcome
		defer func() {
			if r := recover(); r != nil {
				out.panicked, out.didPanic = r, true
			}
			answer <- out
		}()
		out.value = condition()
		out.finished = true
	}()
	select {
	case out := <-answer:
		return out
	case <-time.After(within):
		select {
		case <-answer:
		case <-time.After(settleGrace):
		}
		return outcome{timedOut: true}
	}
}

func check(t testing.TB, condition func() bool, within time.Duration) bool {
	t.Helper()
	out := attempt(condition, within)
	switch {
	case out.didPanic:
		panic(out.panicked)
	case out.timedOut:
		return false
	case !out.finished:
		t.FailNow()
	}
	return out.value
}

func Until(t testing.TB, condition func() bool, waitFor, tick time.Duration, msgAndArgs ...any) {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for {
		remaining := time.Until(deadline)
		if check(t, condition, max(remaining, time.Millisecond)) {
			return
		}
		remaining = time.Until(deadline)
		if remaining <= 0 {
			require.Fail(t, "Condition never satisfied", msgAndArgs...)
			return
		}
		time.Sleep(min(tick, remaining))
	}
}

func Never(t testing.TB, condition func() bool, waitFor, tick time.Duration, msgAndArgs ...any) {
	t.Helper()
	deadline := time.Now().Add(waitFor)
	for {
		remaining := time.Until(deadline)
		if check(t, condition, max(remaining, time.Millisecond)) {
			require.Fail(t, "Condition satisfied", msgAndArgs...)
			return
		}
		remaining = time.Until(deadline)
		if remaining <= 0 {
			return
		}
		time.Sleep(min(tick, remaining))
	}
}
