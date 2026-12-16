package eventually_test

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type recorder struct {
	testing.TB
	failed atomic.Bool
}

func (r *recorder) Errorf(string, ...any) { r.failed.Store(true) }

func (r *recorder) FailNow() { r.failed.Store(true) }

func (r *recorder) Helper() {}

func TestUntil_ReturnsAsSoonAsTheConditionHoldsAndRunsItOnTheCallersGoroutine(t *testing.T) {
	calls := 0
	started := time.Now()

	eventually.Until(t, func() bool {
		calls++
		require.NotNil(t, t.Context(), "a condition may use the test's own context and require, it never leaves the test goroutine")
		return calls == 3
	}, 10*time.Second, time.Millisecond)

	require.Equal(t, 3, calls)
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestUntil_FailsTheTestWhenTheConditionNeverHolds(t *testing.T) {
	r := &recorder{TB: t}

	eventually.Until(r, func() bool { return false }, 30*time.Millisecond, time.Millisecond, "it never came")

	require.True(t, r.failed.Load())
}

func TestNever_PassesWhenTheConditionStaysFalseForTheWholeTime(t *testing.T) {
	r := &recorder{TB: t}
	started := time.Now()

	eventually.Never(r, func() bool { return false }, 40*time.Millisecond, time.Millisecond)

	require.False(t, r.failed.Load())
	require.GreaterOrEqual(t, time.Since(started), 40*time.Millisecond, "it watches for the whole time")
}

func TestNever_FailsAtOnceWhenTheConditionHolds(t *testing.T) {
	r := &recorder{TB: t}
	calls := 0

	eventually.Never(r, func() bool { calls++; return calls == 2 }, time.Second, time.Millisecond)

	require.True(t, r.failed.Load())
	require.Equal(t, 2, calls)
}

type exiting struct {
	testing.TB
	failed atomic.Bool
}

func (e *exiting) Errorf(string, ...any) { e.failed.Store(true) }

func (e *exiting) FailNow() {
	e.failed.Store(true)
	runtime.Goexit()
}

func (e *exiting) Helper() {}

func releasedWhenTheTestEnds(t *testing.T) chan struct{} {
	t.Helper()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	return release
}

func TestUntil_ABlockingConditionDoesNotOutliveTheWaitAndCountsAsNotYetTrue(t *testing.T) {
	r := &recorder{TB: t}
	release := releasedWhenTheTestEnds(t)
	started := time.Now()

	eventually.Until(r, func() bool { <-release; return true }, 80*time.Millisecond, time.Millisecond, "it hung")

	require.True(t, r.failed.Load())
	require.Less(t, time.Since(started), 5*time.Second, "the helper gave up at its own deadline")
}

func TestNever_ABlockingConditionDoesNotOutliveTheWaitAndCountsAsNotYetTrue(t *testing.T) {
	r := &recorder{TB: t}
	release := releasedWhenTheTestEnds(t)
	started := time.Now()

	eventually.Never(r, func() bool { <-release; return true }, 80*time.Millisecond, time.Millisecond)

	require.False(t, r.failed.Load(), "a condition that never answered was never true")
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestUntil_AFailedAssertionInsideTheConditionFailsTheTestAtOnceAndEndsTheWaitWithoutHanging(t *testing.T) {
	r := &exiting{TB: t}
	done := make(chan struct{})
	started := time.Now()

	go func() {
		defer close(done)
		eventually.Until(r, func() bool {
			require.Fail(r, "the condition's own assertion")
			return false
		}, time.Minute, time.Millisecond)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the wait did not end after the assertion failed")
	}
	require.True(t, r.failed.Load())
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestUntil_APanicInsideTheConditionReachesTheTestGoroutine(t *testing.T) {
	require.PanicsWithValue(t, "boom", func() {
		eventually.Until(&recorder{TB: t}, func() bool { panic("boom") }, time.Second, time.Millisecond)
	})
}
