package update_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/update"
)

type releases struct {
	mu    sync.Mutex
	asked int
	tag   string
	err   error
}

func (r *releases) Latest(context.Context) (domain.AppVersion, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked++
	if r.err != nil {
		return domain.AppVersion{}, r.err
	}
	return domain.ParseAppVersion(r.tag)
}

func (r *releases) times() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked
}

type brew struct {
	release chan struct{}
	err     error
}

func (b *brew) Upgrade(context.Context) error {
	<-b.release
	return b.err
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func rig(current, latest string) (*update.Service, *releases, *brew, *clock) {
	r := &releases{tag: latest}
	b := &brew{release: make(chan struct{})}
	c := &clock{at: time.Unix(1_000_000, 0)}
	return update.New(current, r, b, c.now), r, b, c
}

func TestStatus_OffersTheNewerReleaseAndKeepsTheRunningVersion(t *testing.T) {
	svc, _, _, _ := rig("0.1.14", "v0.1.15")

	status := svc.Status(t.Context())

	require.Equal(t, update.Status{Current: "0.1.14", Latest: "0.1.15", Available: true, Phase: update.Idle}, status)
}

func TestStatus_NothingIsOfferedWhenTheRunningVersionIsTheLatestOrAhead(t *testing.T) {
	same, _, _, _ := rig("0.1.14", "0.1.14")
	ahead, _, _, _ := rig("0.1.15", "0.1.14")

	require.False(t, same.Status(t.Context()).Available)
	require.False(t, ahead.Status(t.Context()).Available)
}

func TestStatus_ADevelopmentBuildNeverAsksGitHub(t *testing.T) {
	svc, r, _, _ := rig("dev", "9.9.9")

	status := svc.Status(t.Context())

	require.Equal(t, update.Status{Current: "dev", Phase: update.Idle}, status)
	require.Zero(t, r.times())
}

func TestStatus_AsksAgainOnlyOncePerFreshnessWindow(t *testing.T) {
	svc, r, _, c := rig("0.1.14", "0.1.15")

	svc.Status(t.Context())
	svc.Status(t.Context())
	require.Equal(t, 1, r.times())
	c.at = c.at.Add(update.FreshFor)
	svc.Status(t.Context())
	require.Equal(t, 2, r.times())
}

func TestStatus_AFailedLookupKeepsWhatWasKnownAndSaysNothingWentWrong(t *testing.T) {
	svc, r, _, c := rig("0.1.14", "0.1.15")
	svc.Status(t.Context())
	r.mu.Lock()
	r.err = errors.New("offline")
	r.mu.Unlock()
	c.at = c.at.Add(update.FreshFor)

	status := svc.Status(t.Context())

	require.True(t, status.Available)
	require.Equal(t, "0.1.15", status.Latest)
}

func TestUpgrade_RunsInTheBackgroundAndThenAsksForARestart(t *testing.T) {
	svc, _, b, _ := rig("0.1.14", "0.1.15")

	started, err := svc.Upgrade(t.Context())

	require.NoError(t, err)
	require.Equal(t, update.Upgrading, started.Phase)
	_, again := svc.Upgrade(t.Context())
	require.ErrorIs(t, again, domain.ErrConflict)
	close(b.release)
	eventually.Until(t, func() bool { return svc.Status(t.Context()).Phase == update.Upgraded }, 5*time.Second, time.Millisecond)
	done := svc.Status(t.Context())
	require.False(t, done.Available, "the version on disk is the latest now")
	require.Equal(t, "0.1.14", done.Current, "the running engine is still the old one until it restarts")
}

func TestUpgrade_AFailureIsKeptAndTheUpdateCanBeTriedAgain(t *testing.T) {
	svc, _, b, _ := rig("0.1.14", "0.1.15")
	b.err = errors.New("brew upgrade failed: no network")
	close(b.release)

	_, err := svc.Upgrade(t.Context())
	require.NoError(t, err)
	eventually.Until(t, func() bool { return svc.Status(t.Context()).Phase == update.Failed }, 5*time.Second, time.Millisecond)

	failed := svc.Status(t.Context())
	require.Equal(t, "brew upgrade failed: no network", failed.Failure)
	require.True(t, failed.Available)
	_, again := svc.Upgrade(t.Context())
	require.NoError(t, again)
}

func TestUpgrade_RefusesWhenThereIsNothingNewer(t *testing.T) {
	svc, _, _, _ := rig("0.1.14", "0.1.14")

	_, err := svc.Upgrade(t.Context())

	require.ErrorIs(t, err, domain.ErrInvalid)
}
