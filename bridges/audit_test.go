package bridges_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/usecases/audit"
)

func TestNew_TheAuditServiceChecksTheRealDatabaseAndSeesATamperedEvent(t *testing.T) {
	cfg := teamOf(t, filepath.Join(t.TempDir(), "root"))
	b, err := bridges.New(t.Context(), cfg, logger)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	intact, err := b.Audit.Verify(t.Context())

	require.NoError(t, err)
	require.True(t, intact.OK)
	require.EqualValues(t, 15, intact.Events, "one event for each of the 15 personas")
	require.False(t, intact.CheckedAt.IsZero())

	raw, err := sql.Open("sqlite", "file:"+cfg.DatabasePath()+"?_pragma=busy_timeout(5000)")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	changed, err := raw.ExecContext(t.Context(), `UPDATE events SET payload = '{}' WHERE seq = 7`)
	require.NoError(t, err)
	rows, err := changed.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	broken, err := b.Audit.Verify(t.Context())

	require.NoError(t, err)
	require.False(t, broken.OK)
	require.EqualValues(t, 7, broken.FirstBadSeq)
	require.Equal(t, audit.HashMismatch, broken.Reason)
	require.EqualValues(t, 6, broken.Events)
}
