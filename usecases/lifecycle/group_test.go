package lifecycle_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/lifecycle"
)

func TestGroup_ARunningGoroutineMayStartAnotherWhileCloseWaitsAndNothingStartsAfterClose(t *testing.T) {
	var group lifecycle.Group
	started := make(chan struct{})
	release := make(chan struct{})
	var late atomic.Bool
	var refused atomic.Bool

	require.True(t, group.Go(func() {
		close(started)
		<-release
		if !group.Go(func() { late.Store(true) }) {
			refused.Store(true)
		}
	}))
	<-started

	var closing sync.WaitGroup
	closing.Go(group.Close)
	eventually.Until(t, func() bool { return !group.Go(func() {}) }, 5*time.Second, time.Millisecond, "Close never began refusing")
	close(release)
	closing.Wait()

	require.True(t, refused.Load(), "a goroutine that asks for a new one after Close began is told no")
	require.False(t, late.Load(), "and the new one never runs")
	require.False(t, group.Go(func() { t.Error("ran after Close") }))
}

func TestGroup_CloseWaitsForEveryGoroutineStartedBeforeIt(t *testing.T) {
	var group lifecycle.Group
	var done atomic.Int32
	release := make(chan struct{})
	for range 5 {
		require.True(t, group.Go(func() {
			<-release
			done.Add(1)
		}))
	}
	var closed atomic.Bool
	var closing sync.WaitGroup
	closing.Go(func() {
		group.Close()
		closed.Store(true)
	})
	require.False(t, closed.Load())
	close(release)
	closing.Wait()

	require.Equal(t, int32(5), done.Load())
}
