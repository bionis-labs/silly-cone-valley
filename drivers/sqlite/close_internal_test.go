package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"modernc.org/sqlite"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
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

func TestClose_ReportsAQueryThatNeverEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scv.db")
	synctest.Test(t, func(t *testing.T) {
		s, err := Open(t.Context(), path)
		require.NoError(t, err)
		reading, err := s.readers.Conn(t.Context())
		require.NoError(t, err)

		require.ErrorContains(t, s.Close(), "a query is still running 5s after the close")

		require.NoError(t, reading.Close())
	})
}

type gatedConnector struct {
	driver.Connector
	gated   bool
	reached chan struct{}
	pass    chan struct{}
}

func (c *gatedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if c.gated {
		c.reached <- struct{}{}
		<-c.pass
	}
	return c.Connector.Connect(ctx)
}

func TestClose_DoesNotWaitForAConnectionThatWasAskedForAndNeverOpened(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scv.db")
	for range 20 {
		inner, err := sqlite.NewConnector("file:" + path)
		require.NoError(t, err)
		gate := &gatedConnector{Connector: inner, reached: make(chan struct{}, 2), pass: make(chan struct{})}
		pool := sql.OpenDB(&poolConnector{Connector: gate})
		pool.SetMaxOpenConns(2)
		first, err := pool.Conn(t.Context())
		require.NoError(t, err)
		second, err := pool.Conn(t.Context())
		require.NoError(t, err)
		gate.gated = true
		for range 2 {
			go func() { _, _ = pool.Conn(t.Context()) }()
		}
		eventually.Until(t, func() bool { return pool.Stats().WaitCount == 2 }, 5*time.Second, time.Millisecond)
		for _, broken := range []*sql.Conn{first, second} {
			require.ErrorIs(t, broken.Raw(func(any) error { return driver.ErrBadConn }), driver.ErrBadConn)
		}
		<-gate.reached
		closed := make(chan error, 1)

		go func() { closed <- pool.Close() }()

		eventually.Until(t, func() bool { return pool.PingContext(t.Context()) != nil }, 5*time.Second, time.Millisecond)
		close(gate.pass)
		select {
		case err := <-closed:
			require.NoError(t, err)
		case <-time.After(time.Second):
			require.FailNow(t, "the close waits for a connection that nobody opened")
		}
	}
}

func TestPoolConnector_OpensNothingAfterTheClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scv.db")
	inner, err := sqlite.NewConnector("file:" + path)
	require.NoError(t, err)
	connector := &poolConnector{Connector: inner}
	require.NoError(t, connector.Close())

	_, err = connector.Connect(t.Context())

	require.ErrorIs(t, err, errPoolClosed)
	require.NoFileExists(t, path)
}
