//go:build unix

package boardfile

import (
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestLoad_APipeInPlaceOfTheFileIsMovedAsideWithoutBlockingOnIt(t *testing.T) {
	r := newRig(t)
	require.NoError(t, syscall.Mkfifo(r.path, 0o600))

	board, err := r.store.Load(t.Context())

	require.NoError(t, err)
	require.Equal(t, domain.EmptyBoard(), board)
	require.Equal(t, []string{"always-blue.json.bad-20261202T100000Z"}, r.names(t))
	require.Equal(t, 1, strings.Count(r.log.String(), "\n"))
}
