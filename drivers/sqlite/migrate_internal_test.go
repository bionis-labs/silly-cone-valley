package sqlite

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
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
