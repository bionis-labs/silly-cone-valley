package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestClose_WaitsForAQueryThatIsStillRunningSoTheFilesAreItsOwnersAfterwards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scv.db")
	s, err := Open(t.Context(), path)
	require.NoError(t, err)
	reading, err := s.readers.Conn(t.Context())
	require.NoError(t, err)
	closed := make(chan error, 1)

	go func() { closed <- s.Close() }()

	select {
	case err := <-closed:
		require.FailNow(t, "the store closed under a running query", "%v", err)
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, reading.Close())
	require.NoError(t, <-closed)
	require.NoFileExists(t, path+"-wal")
	require.NoFileExists(t, path+"-shm")
}
