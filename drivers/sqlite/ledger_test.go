package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestStore_ADigestOfTheWrongLengthMatchesNoRequest(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	_, err := rawDB(t, path).ExecContext(t.Context(), `INSERT INTO commands(key, result, digest) VALUES ('odd', '{}', x'0102')`)
	require.NoError(t, err)

	got, found, err := s.Lookup(t.Context(), "odd")

	require.NoError(t, err)
	require.True(t, found)
	require.NotEqual(t, domain.DigestOf([]byte("any request")), got.Digest, "a damaged digest must refuse, not replay for anyone")
}
