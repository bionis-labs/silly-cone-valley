package sqlite_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

var _ contract.Store = (*sqlite.Store)(nil)

var at = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

func open(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	s, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func newPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "engine.db")
}

func rawDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func emptyDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	s, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, s.Close())
	return rawDB(t, path)
}

func TestStore_Contract(t *testing.T) {
	contract.Run(t, func(t *testing.T) contract.Store { return open(t, newPath(t)) })
}

func TestStore_DataSurvivesReopen(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	team := domain.Cast()[:3]
	for _, p := range team {
		require.NoError(t, first.Save(t.Context(), p, p.Created(at)))
	}
	name, err := domain.ParseName("Erl")
	require.NoError(t, err)
	renamed, updated := team[0].Rename(name, at)
	require.NoError(t, first.Save(t.Context(), renamed, updated...))
	require.NoError(t, first.Record(t.Context(), "k1", domain.DigestOf([]byte("x")), []byte(`{"ok":true}`)))
	require.NoError(t, first.Close())

	second := open(t, path)

	snap, err := second.Snapshot(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 4, snap.AsOf)
	require.Equal(t, []domain.Persona{renamed, team[1], team[2]}, snap.Personas)
	entries, err := second.After(t.Context(), 3, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, updated[0], entries[0].Event)
	got, found, err := second.Lookup(t.Context(), "k1")
	require.NoError(t, err)
	require.True(t, found)
	require.JSONEq(t, `{"ok":true}`, string(got.Result))
	require.Equal(t, domain.DigestOf([]byte("x")), got.Digest)
	require.NoError(t, second.VerifyChain(t.Context()))
}

func TestStore_EventTimesComeBackInUTC(t *testing.T) {
	s := open(t, newPath(t))
	p := domain.Cast()[0]
	santiago := time.FixedZone("CLST", -3*3600)
	local := time.Date(2026, 11, 25, 9, 30, 15, 123456789, santiago)

	require.NoError(t, s.Save(t.Context(), p, p.Created(local)))

	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, p.Created(local.UTC()), entries[0].Event)
}

func TestStore_VerifyChainPassesOnAHealthyLog(t *testing.T) {
	s := open(t, newPath(t))
	for _, p := range domain.Cast()[:3] {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}

	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_VerifyChainReportsTheFirstTamperedSequence(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	for _, p := range domain.Cast()[:4] {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}

	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET payload = '{}' WHERE seq = 3`)
	require.NoError(t, err)

	err = s.VerifyChain(t.Context())
	require.ErrorIs(t, err, sqlite.ErrChainBroken)
	require.ErrorContains(t, err, "seq 3")
}

func TestStore_VerifyChainDetectsADeletedEvent(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	for _, p := range domain.Cast()[:4] {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}

	_, err := rawDB(t, path).ExecContext(t.Context(), `DELETE FROM events WHERE seq = 2`)
	require.NoError(t, err)

	err = s.VerifyChain(t.Context())
	require.ErrorIs(t, err, sqlite.ErrChainBroken)
	require.ErrorContains(t, err, "seq 3")
}

func TestStore_CorruptRowsFailWithAWrappedError(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	p := domain.Cast()[0]
	require.NoError(t, s.Save(t.Context(), p, p.Created(at)))

	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET type = 'persona.exploded' WHERE seq = 1`)
	require.NoError(t, err)

	_, err = s.After(t.Context(), 0, 10)
	require.ErrorContains(t, err, "sqlite: after: seq 1")
	require.ErrorContains(t, err, "unknown event type")
}

func TestStore_AFirstRunEventWithAStateNobodyWroteFailsToDecode(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	closed, events := domain.FirstRun{}.Close(domain.FirstRunSkipped, at)
	require.NoError(t, s.SaveFirstRun(t.Context(), closed, events...))

	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET payload = '{"state":"open"}' WHERE seq = 1`)
	require.NoError(t, err)

	_, err = s.After(t.Context(), 0, 10)
	require.ErrorContains(t, err, "sqlite: after: seq 1")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestStore_TheFirstRunTableRefusesAStateThatIsNotAnEnd(t *testing.T) {
	path := newPath(t)
	_ = open(t, path)

	for _, state := range []string{"open", "", "done"} {
		_, err := rawDB(t, path).ExecContext(t.Context(), `INSERT INTO first_run(id, state) VALUES(1, ?)`, state)
		require.ErrorContains(t, err, "CHECK constraint failed", state)
	}
	_, err := rawDB(t, path).ExecContext(t.Context(), `INSERT INTO first_run(id, state) VALUES(2, 'skipped')`)
	require.ErrorContains(t, err, "CHECK constraint failed")
}

func TestStore_ConcurrentSavesLeaveAGaplessSequence(t *testing.T) {
	s := open(t, newPath(t))
	p := domain.Cast()[0]
	require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	const writers, perWriter = 8, 10
	name, err := domain.ParseName("Erl")
	require.NoError(t, err)

	failures := make([]error, writers)
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() {
			for range perWriter {
				renamed, event := p.Rename(name, at)
				failures[w] = errors.Join(failures[w], s.Save(t.Context(), renamed, event...))
			}
		})
	}
	wg.Wait()
	require.NoError(t, errors.Join(failures...))

	total := 1 + writers*perWriter
	entries, err := s.After(t.Context(), 0, total+10)
	require.NoError(t, err)
	require.Len(t, entries, total)
	for i, e := range entries {
		require.EqualValues(t, i+1, e.Seq)
	}
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_ASecondMigrationRunChangesNothing(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	require.NoError(t, first.Close())
	appliedAt := func() string {
		var got string
		require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `SELECT group_concat(version || '@' || applied_at) FROM schema_migrations`).Scan(&got))
		return got
	}
	before := appliedAt()

	open(t, path)

	require.Equal(t, before, appliedAt())
	require.Contains(t, before, "1@")
}

func TestStore_ADatabaseFromBeforeTheBaselineIsRefusedWithASentenceAndLeftAsItWas(t *testing.T) {
	path := newPath(t)
	db := rawDB(t, path)
	_, err := db.ExecContext(t.Context(), `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
		WITH RECURSIVE v(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM v WHERE n < 38)
		INSERT INTO schema_migrations SELECT n, '2026-12-06T00:00:00Z' FROM v`)
	require.NoError(t, err)

	_, err = sqlite.Open(t.Context(), path)

	require.ErrorContains(t, err, "records schema version 11, which this build does not have")
	require.ErrorContains(t, err, "move the data folder aside")
	var tables int
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT count(*) FROM sqlite_master WHERE type = 'table'`).Scan(&tables))
	require.Equal(t, 1, tables, "nothing is created in a database the build refuses")
}

func TestStore_RunsInWriteAheadLogMode(t *testing.T) {
	path := newPath(t)
	open(t, path)

	var mode string
	require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `PRAGMA journal_mode`).Scan(&mode))

	require.Equal(t, "wal", mode)
}

func TestStore_SaveRollsBackThePersonaWhenAnEventFails(t *testing.T) {
	s := open(t, newPath(t))
	p := domain.Cast()[0]

	err := s.Save(t.Context(), p, unknownEvent{})

	require.ErrorContains(t, err, "unknown event type")
	_, err = s.Get(t.Context(), p.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
}

type unknownEvent struct{}

func (unknownEvent) EventName() string { return "persona.exploded" }

func (unknownEvent) OccurredAt() time.Time { return at }
