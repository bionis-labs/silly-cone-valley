package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func saveSample(t *testing.T, s *sqlite.Store) {
	t.Helper()
	var personaEvents, runEvents []domain.Event
	for _, e := range contract.SampleEvents(t) {
		if _, ok := domain.RunOf(e); ok {
			runEvents = append(runEvents, e)
		} else {
			personaEvents = append(personaEvents, e)
		}
	}
	require.NoError(t, s.Save(t.Context(), domain.Cast()[0], personaEvents...))
	require.NoError(t, s.SaveRun(t.Context(), contract.SampleRun(t), runEvents...))
}

func TestStore_RunEventsKeepTheHashChainValid(t *testing.T) {
	s := open(t, newPath(t))
	saveSample(t, s)

	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_TheRunIDColumnIsOutsideTheHash(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	saveSample(t, s)

	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET run_id = 'edited' WHERE run_id IS NOT NULL`)

	require.NoError(t, err)
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_RunsSurviveAReopen(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	run := contract.SampleRun(t)
	run, _, err = run.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, at)
	require.NoError(t, err)
	run, _, err = run.OpenApproval(domain.ApprovalRequest{ID: "11111111-1111-4111-8111-111111111111", ToolUseID: "toolu_1", Tool: "Bash", Input: []byte(`{"command":"ls"}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}, at)
	require.NoError(t, err)
	require.NoError(t, first.SaveRun(t.Context(), run))
	require.NoError(t, first.Close())

	second := open(t, path)
	got, err := second.GetRun(t.Context(), run.ID())

	require.NoError(t, err)
	require.Equal(t, run, got)
}

func TestStore_SaveRunRollsBackTheRunWhenAnEventFails(t *testing.T) {
	s := open(t, newPath(t))
	run := contract.SampleRun(t)

	err := s.SaveRun(t.Context(), run, unknownEvent{})

	require.ErrorContains(t, err, "unknown event type")
	_, err = s.GetRun(t.Context(), run.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
}
