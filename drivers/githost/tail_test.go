package githost

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTail_KeepsOnlyTheEndAndAllOfItWithNoLimit(t *testing.T) {
	short, whole := tail{most: 10}, tail{}
	for range 1000 {
		for _, out := range []*tail{&short, &whole} {
			n, err := out.Write([]byte("0123456"))
			require.NoError(t, err)
			require.Equal(t, 7, n)
		}
		require.LessOrEqual(t, len(short.kept), 20)
	}

	require.Equal(t, "4560123456", string(short.last()))
	require.Equal(t, bytes.Repeat([]byte("0123456"), 1000), whole.last())
}
