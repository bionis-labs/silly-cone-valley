package enginerun_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type shown struct {
	mu   sync.Mutex
	urls []string
}

func (s *shown) show(url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urls = append(s.urls, url)
}

func (s *shown) all() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.urls...)
}

func follow(t *testing.T, l enginerun.Launcher, current string) (*shown, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	l.FollowEvery = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	got := &shown{}
	done := make(chan struct{})
	go func() {
		l.Follow(ctx, current, got.show)
		close(done)
	}()
	t.Cleanup(cancel)
	return got, cancel, done
}

func killEngine(t *testing.T, l enginerun.Launcher) {
	t.Helper()
	info, err := l.Dir.ReadInfo()
	require.NoError(t, err)
	proc, err := os.FindProcess(info.PID)
	require.NoError(t, err)
	require.NoError(t, proc.Signal(syscall.SIGKILL))
}

func TestFollow_AKilledEngineIsRestartedAndTheWindowIsPointedAtTheNewOne(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	first, err := l.Ensure(t.Context())
	require.NoError(t, err)
	got, _, _ := follow(t, l, first)

	killEngine(t, l)

	eventually.Until(t, func() bool { return len(got.all()) == 1 }, 20*time.Second, 20*time.Millisecond)
	require.NotEqual(t, first, got.all()[0])
	require.Contains(t, got.all()[0], "/#t=fake-token")
	info, err := l.Dir.ReadInfo()
	require.NoError(t, err)
	require.Contains(t, got.all()[0], ":"+strconv.Itoa(info.Port)+"/")
}

func TestFollow_AHealthyEngineIsLeftAlone(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	first, err := l.Ensure(t.Context())
	require.NoError(t, err)
	before, err := l.Dir.ReadInfo()
	require.NoError(t, err)
	got, _, _ := follow(t, l, first)

	time.Sleep(300 * time.Millisecond)

	require.Empty(t, got.all())
	after, err := l.Dir.ReadInfo()
	require.NoError(t, err)
	require.Equal(t, before.PID, after.PID)
}

func TestFollow_AnEngineStartedByAnotherAppIsAdoptedNotDuplicated(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	first, err := l.Ensure(t.Context())
	require.NoError(t, err)
	require.NoError(t, l.Dir.WriteToken("rotated"))
	got, _, _ := follow(t, l, first)

	eventually.Until(t, func() bool { return len(got.all()) == 1 }, 5*time.Second, 20*time.Millisecond)

	require.Contains(t, got.all()[0], "/#t=rotated")
}

func TestFollow_StopsWhenItsContextEnds(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	first, err := l.Ensure(t.Context())
	require.NoError(t, err)
	_, cancel, done := follow(t, l, first)

	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Follow kept running after its context ended")
	}
}

type countedWarnings struct{ n *atomic.Int32 }

func (countedWarnings) Enabled(context.Context, slog.Level) bool { return true }
func (c countedWarnings) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		c.n.Add(1)
	}
	return nil
}
func (c countedWarnings) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c countedWarnings) WithGroup(string) slog.Handler      { return c }

func TestFollow_WhenTheEngineCannotBeRestartedItKeepsTryingWithAGrowingPauseAndShowsNothing(t *testing.T) {
	l := newLauncher(t)
	first, err := l.Ensure(t.Context())
	require.NoError(t, err)
	var warnings atomic.Int32
	l.Logger = slog.New(countedWarnings{n: &warnings})
	l.Executable = filepath.Join(t.TempDir(), "does-not-exist")
	got, _, _ := follow(t, l, first)
	killEngine(t, l)

	eventually.Until(t, func() bool { return warnings.Load() >= 3 }, 10*time.Second, 10*time.Millisecond)
	atThree := time.Now()
	time.Sleep(300 * time.Millisecond)

	require.Less(t, warnings.Load(), int32(3+300/40), "a fixed pause would try every 40 ms from here on, since %s", atThree)
	require.Empty(t, got.all())
}

func TestFollow_AnEngineThatAnswersAgainAfterTwoMissesIsNotReloaded(t *testing.T) {
	w := enginerun.NewWatch("a")
	require.Equal(t, enginerun.Stay, w.Judge("", false))
	require.Equal(t, enginerun.Restart, w.Judge("", false))

	require.False(t, w.Restarted("a"))
	require.True(t, w.Restarted("b"))
}

func TestWatch_OneMissIsForgivenTwoRestartAndAnAnswerResetsTheCount(t *testing.T) {
	w := enginerun.NewWatch("a")

	require.Equal(t, enginerun.Stay, w.Judge("a", true))
	require.Equal(t, enginerun.Stay, w.Judge("", false))
	require.Equal(t, enginerun.Stay, w.Judge("a", true))
	require.Equal(t, enginerun.Stay, w.Judge("", false))
	require.Equal(t, enginerun.Restart, w.Judge("", false))
	require.Equal(t, enginerun.Restart, w.Judge("", false))
}

func TestWatch_AnotherAddressRepointsTheWindowOnce(t *testing.T) {
	w := enginerun.NewWatch("a")

	require.Equal(t, enginerun.Repoint, w.Judge("b", true))
	require.Equal(t, enginerun.Stay, w.Judge("b", true))
}
