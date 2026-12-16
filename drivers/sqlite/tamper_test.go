package sqlite_test

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

type tamperer struct{ db *sql.DB }

func (tp tamperer) exec(t *testing.T, query string, seq uint64) {
	t.Helper()
	result, err := tp.db.ExecContext(t.Context(), query, seq)
	require.NoError(t, err)
	changed, err := result.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, changed, fmt.Sprintf("no event with sequence %d", seq))
}

func (tp tamperer) ChangeEvent(t *testing.T, seq uint64) {
	t.Helper()
	tp.exec(t, `UPDATE events SET payload = '{}' WHERE seq = ?`, seq)
}

func (tp tamperer) DeleteEvent(t *testing.T, seq uint64) {
	t.Helper()
	tp.exec(t, `DELETE FROM events WHERE seq = ?`, seq)
}

func (tp tamperer) BreakLink(t *testing.T, seq uint64) {
	t.Helper()
	tp.exec(t, `UPDATE events SET prev_hash = zeroblob(32) WHERE seq = ?`, seq)
}

func TestStore_ChainContract(t *testing.T) {
	contract.Chain(t, func(t *testing.T) (contract.Store, contract.Tamper) {
		path := newPath(t)
		return open(t, path), tamperer{db: rawDB(t, path)}
	})
}
