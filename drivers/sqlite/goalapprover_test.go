package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func TestStore_AGoalApprovalNamesWhoApprovedItAndAnyOtherApproverIsAReadError(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	require.NoError(t, s.SaveProject(t.Context(), contract.SampleWorkSet(t).Project))
	require.NoError(t, s.SaveGoal(t.Context(), contract.SampleGoal(t), contract.SampleGoalEvents(t)...))
	var seq uint64
	require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `SELECT seq FROM events WHERE type = 'goal.approved'`).Scan(&seq))

	entries, err := s.After(t.Context(), seq-1, 1)
	require.NoError(t, err)
	require.Equal(t, domain.ApprovedByOwner, entries[0].Event.(domain.GoalApproved).By)

	for _, payload := range []string{`json_remove(payload, '$.approved_by')`, `json_set(payload, '$.approved_by', 'someone')`} {
		_, err = rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET payload = `+payload+` WHERE seq = ?`, seq)
		require.NoError(t, err)
		_, err = s.After(t.Context(), seq-1, 1)
		require.ErrorContains(t, err, "approved_by", payload)
	}
}
