package brewupgrade

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTail_KeepsTheEndOfALongOutputOnOneLine(t *testing.T) {
	out := strings.Repeat("noise\n", 200) + "Error: Cask is not installed\n"

	got := tail([]byte(out))

	require.LessOrEqual(t, len(got), tailBytes+len("…"))
	require.True(t, strings.HasSuffix(got, "Error: Cask is not installed"))
	require.NotContains(t, got, "\n")
}

func TestTail_AShortOutputComesBackWhole(t *testing.T) {
	require.Equal(t, "Error: no such cask", tail([]byte("  Error:\n no such cask \n")))
}
