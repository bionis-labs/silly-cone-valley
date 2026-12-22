package gitrepo

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWhole_OutputCutAtTheLimitIsAnErrorAndNotHalfAnAnswer(t *testing.T) {
	g, err := New(t.TempDir(), os.Environ())
	require.NoError(t, err)

	out, err := g.whole(t.Context(), invocation{dir: t.TempDir(), limit: 4}, "version")

	require.ErrorIs(t, err, errCityTooLarge)
	require.Empty(t, out)
}
