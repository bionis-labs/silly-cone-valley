package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func busyRun(t *testing.T) domain.Run {
	t.Helper()
	r := runIn(t, domain.RunStateLive)
	r, _, err := r.OpenApproval(request("a"), at)
	require.NoError(t, err)
	r, _, err = r.OpenApproval(request("b"), at)
	require.NoError(t, err)
	r, _, err = r.DecideApproval(request("a").ID, domain.ApprovalAllowed, "ok", at)
	require.NoError(t, err)
	r, _, err = r.TurnStarted()
	require.NoError(t, err)
	return r
}

func TestRestoreRun_RebuildsWhatSnapshotDescribes(t *testing.T) {
	for name, r := range map[string]domain.Run{
		"starting": mustRun(t), "busy and waiting": busyRun(t), "ended": runIn(t, domain.RunStateEnded), "hibernated": runIn(t, domain.RunStateHibernated),
	} {
		restored, err := domain.RestoreRun(r.Snapshot())

		require.NoError(t, err, name)
		require.Equal(t, r, restored, name)
	}
}

func TestRestoreRun_TheSnapshotIsACopy(t *testing.T) {
	r := busyRun(t)
	snapshot := r.Snapshot()

	snapshot.Approvals[1].Input[0] = 'X'
	snapshot.Approvals = nil

	require.Len(t, r.Approvals(), 2)
	require.Equal(t, `{"command":"rm -rf build"}`, string(r.OpenApprovals()[0].Input()))
}

func TestRestoreRun_RefusesWhatNoRunCouldHaveBeen(t *testing.T) {
	tests := map[string]func(*domain.RunSnapshot){
		"unknown state":              func(s *domain.RunSnapshot) { s.State = "dreaming" },
		"ended without a reason":     func(s *domain.RunSnapshot) { s.State, s.EndedAs = domain.RunStateEnded, "" },
		"a reason without ending":    func(s *domain.RunSnapshot) { s.EndedAs = domain.OutcomeStopped },
		"open card on a stopped run": func(s *domain.RunSnapshot) { s.State = domain.RunStateHibernated },
		"unknown approval state":     func(s *domain.RunSnapshot) { s.Approvals[0].State = "pending" },
		"open card without input":    func(s *domain.RunSnapshot) { s.Approvals[1].Input = nil },
		"closed card with input":     func(s *domain.RunSnapshot) { s.Approvals[0].Input = []byte("x") },
		"decided without decision":   func(s *domain.RunSnapshot) { s.Approvals[0].Decision = "" },
		"tier that never asks":       func(s *domain.RunSnapshot) { s.Approvals[1].Tier = domain.TierT0 },
	}
	for name, corrupt := range tests {
		snapshot := busyRun(t).Snapshot()
		corrupt(&snapshot)

		_, err := domain.RestoreRun(snapshot)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestRunOf_ReadsTheRunAnEventBelongsTo(t *testing.T) {
	r := runIn(t, domain.RunStateLive)

	id, ok := domain.RunOf(r.Said(domain.RoleOwner, "hi", at))
	require.True(t, ok)
	require.Equal(t, r.ID(), id)

	_, ok = domain.RunOf(domain.PersonaUpdated{})
	require.False(t, ok)
}
