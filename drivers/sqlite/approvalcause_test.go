package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func askedToRead(t *testing.T) (domain.Run, []domain.Event) {
	t.Helper()
	run, events, err := contract.SampleRun(t).InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, time.Now())
	require.NoError(t, err)
	run, more, err := run.OpenApproval(domain.ApprovalRequest{ID: "11111111-1111-4111-8111-111111111111", ToolUseID: "toolu_1", Tool: "Read", Input: []byte(`{"file_path":"/etc/hosts"}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}, time.Now())
	require.NoError(t, err)
	return run, append(events, more...)
}

func TestStore_AnApprovalKeepsItsCauseInTheRowAndTheEvent(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	run, events := askedToRead(t)
	require.NoError(t, s.SaveRun(t.Context(), run, events...))

	got, err := s.Runs(t.Context())
	require.NoError(t, err)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)

	require.Equal(t, domain.CauseRuntimeAsk, got.Runs[0].OpenApprovals()[0].Cause())
	require.Equal(t, domain.CauseRuntimeAsk, entries[len(entries)-1].Event.(domain.ApprovalOpened).Cause)
}

func TestStore_AnApprovalWithACauseThisEngineDoesNotKnowIsAnErrorNotAGuess(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	run, events := askedToRead(t)
	require.NoError(t, s.SaveRun(t.Context(), run, events...))
	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE approvals SET cause = 'from_a_newer_engine'`)
	require.NoError(t, err)
	_, err = rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET payload = json_remove(payload, '$.reason') WHERE type = 'approval.opened'`)
	require.NoError(t, err)

	_, runsErr := s.Runs(t.Context())
	_, eventsErr := s.After(t.Context(), 0, 10)

	require.ErrorContains(t, runsErr, "reason")
	require.ErrorContains(t, eventsErr, "approval.opened")
}
