package run_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestStopped_ReadsOnlyTheRunsThatHaveNotEnded(t *testing.T) {
	r := newRig(t)
	crashed, session := r.goLive(t, "richard")
	ended, _ := r.goLive(t, "dinesh")
	require.NoError(t, r.svc.Stop(t.Context(), ended.ID))
	session.crash(3)
	r.waitFor(t, crashed.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	before := r.reads.full.Load()

	got, err := r.svc.Stopped(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.RunID{domain.RunID(crashed.ID)}, got)
	require.Equal(t, before, r.reads.full.Load(), "the schedule asks this every tick and must not read the history")
}

func TestRecover_ReadsOnlyTheRunsThatHaveNotEndedAndInterruptsTheLiveOnes(t *testing.T) {
	r := newRig(t)
	live, _ := r.goLive(t, "erlich")
	ended, _ := r.goLive(t, "dinesh")
	require.NoError(t, r.svc.Stop(t.Context(), ended.ID))
	before := r.reads.full.Load()

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, before, r.reads.full.Load())
	require.Equal(t, "interrupted", r.view(t, live.ID).State)
	require.Equal(t, "ended", r.view(t, ended.ID).State)
}
