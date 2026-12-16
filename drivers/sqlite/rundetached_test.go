package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	oldRunID      = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a31"
	detachedRunID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a32"
	runSession    = "6c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a31"
)

func TestStore_ARunWrittenBeforeDetachedRunsExistedReadsAsNotDetachedAndASavedDetachedRunStaysDetachedAcrossAReopen(t *testing.T) {
	path := newPath(t)
	db := emptyDatabase(t, path)
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO runs(id, position, persona_id, workspace, model, window, confined, session, resumes, state, turn_running, turns, ended_as)
		VALUES ('`+oldRunID+`', 1, 'erlich', '/data/ws/old', 'sonnet', 0, 0, '`+runSession+`', 1, 'live', 0, 3, '')`)
	require.NoError(t, err)

	s := open(t, path)
	before, err := s.Runs(t.Context())
	require.NoError(t, err)
	require.Len(t, before.Runs, 1)
	old := before.Runs[0]
	require.False(t, old.Detached(), "the new column defaults to a run that was never detached")
	require.True(t, old.ResumesSession())
	require.Equal(t, domain.SessionID(runSession), old.Session())
	require.Equal(t, 3, old.Turns())

	workspace, err := domain.ParseWorkspace("/data/ws/research")
	require.NoError(t, err)
	model, err := domain.ParseModel("sonnet")
	require.NoError(t, err)
	detached, events := domain.StartDetachedRunInSession(domain.RunID(detachedRunID), "laurie", workspace, model, 0, false, domain.SessionID(detachedRunID), time.Now())
	require.NoError(t, s.SaveRun(t.Context(), detached, events...))
	require.NoError(t, s.Close())

	reopened := open(t, path)
	after, err := reopened.Runs(t.Context())
	require.NoError(t, err)
	require.Len(t, after.Runs, 2)
	byID := map[string]domain.Run{}
	for _, r := range after.Runs {
		byID[r.ID().String()] = r
	}
	require.False(t, byID[oldRunID].Detached())
	require.True(t, byID[detachedRunID].Detached())
	require.False(t, byID[detachedRunID].ResumesSession())
}
