package sqlite

import (
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/chatsearch"
)

func TestReadMigrations_TwoFilesWithTheSameVersionAreRefusedNotSilentlySkipped(t *testing.T) {
	files := fstest.MapFS{
		"migrations/0019_persona_look.sql":   {Data: []byte("SELECT 1;")},
		"migrations/0019_something_else.sql": {Data: []byte("SELECT 2;")},
	}

	_, err := readMigrations(files)

	require.ErrorContains(t, err, "have the same version 19")
	require.ErrorContains(t, err, "0019_persona_look.sql")
	require.ErrorContains(t, err, "0019_something_else.sql")
}

func TestReadMigrations_DistinctVersionsAreAllRead(t *testing.T) {
	files := fstest.MapFS{
		"migrations/0001_init.sql":  {Data: []byte("SELECT 1;")},
		"migrations/0002_more.sql":  {Data: []byte("SELECT 2;")},
		"migrations/0010_later.sql": {Data: []byte("SELECT 3;")},
	}

	got, err := readMigrations(files)

	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, 10, got[2].version)
}

func TestLoadMigrations_TheRealOnesHaveUniqueVersions(t *testing.T) {
	got, err := loadMigrations()

	require.NoError(t, err)
	require.NotEmpty(t, got)
}

func TestMigrate_GoalsAlreadyThereRecordTheirStateAndNoInventedTime(t *testing.T) {
	db, err := openPool(filepath.Join(t.TempDir(), "scv.db"), "immediate", false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
	require.NoError(t, err)
	all, err := loadMigrations()
	require.NoError(t, err)
	for _, m := range all {
		if m.version < 8 {
			require.NoError(t, apply(t.Context(), db, m))
		}
	}
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO projects(id, position, name) VALUES ('p', 1, 'Silly-Cone Valley');
		INSERT INTO goals(id, position, project_id, brief, root_bases, state, plan, problem, send_back, task_ids, landings)
		VALUES ('g', 1, 'p', 'brief', '[]', 'ready_to_ship', '{}', '', '', '[]', '[]')`)
	require.NoError(t, err)

	require.NoError(t, migrate(t.Context(), db))

	var since, state string
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT state_since, since_state FROM goals WHERE id = 'g'`).Scan(&since, &state))
	require.Empty(t, since)
	require.Equal(t, "ready_to_ship", state)
}

func TestMigrate_AGoalSavedBeforeSchedulesReadsBackWithNone(t *testing.T) {
	db, err := openPool(filepath.Join(t.TempDir(), "scv.db"), "immediate", false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
	require.NoError(t, err)
	all, err := loadMigrations()
	require.NoError(t, err)
	for _, m := range all {
		if m.version <= 9 {
			require.NoError(t, apply(t.Context(), db, m))
		}
	}
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO projects(id, position, name) VALUES ('5a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02', 1, 'Silly-Cone Valley');
		INSERT INTO goals(id, position, project_id, brief, root_bases, state, plan, problem, send_back, task_ids, landings)
		VALUES ('5a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01', 1, '5a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02', 'brief', '[]', 'planning', '{}', '', '', '[]', '[]')`)
	require.NoError(t, err)

	require.NoError(t, migrate(t.Context(), db))

	goals, err := queryGoals(t.Context(), db, ``)
	require.NoError(t, err)
	require.Len(t, goals, 1)
	require.Empty(t, goals[0].Schedule())
}

func TestMigrate_MessagesAlreadyThereAreSearchableAndTheChainStillVerifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scv.db")
	db, err := openPool(path, "immediate", false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`)
	require.NoError(t, err)
	all, err := loadMigrations()
	require.NoError(t, err)
	for _, m := range all {
		if m.version < 11 {
			require.NoError(t, apply(t.Context(), db, m))
		}
	}
	tx, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	when := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	_, err = appendEvents(t.Context(), tx, []domain.Event{
		domain.RunMessage{RunID: "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", Role: domain.RoleOwner, Text: "written before the index", At: when},
		domain.RoomSaid{RoomID: "6d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", Part: domain.RoomPartOwner, Text: "said before the index", At: when},
		domain.SettingsChanged{To: "before", At: when},
	})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	require.NoError(t, db.Close())

	s, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	var found []string
	require.NoError(t, s.ChatLines(t.Context(), []string{"before"}, 0, func(l chatsearch.Line) bool {
		found = append(found, l.Text)
		return true
	}))
	require.Equal(t, []string{"said before the index", "written before the index"}, found)
	require.NoError(t, s.VerifyChain(t.Context()))
}
