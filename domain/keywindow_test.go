package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseKeyWindow_OnlyTheFiveChoicesAreKept(t *testing.T) {
	for _, seconds := range []int{0, 3600, 28800, 86400, 604800} {
		window, err := ParseKeyWindow(seconds)
		require.NoError(t, err)
		require.Equal(t, seconds, window.Seconds())
	}
	for _, seconds := range []int{-1, 1, 60, 7200, 2592000} {
		_, err := ParseKeyWindow(seconds)
		require.ErrorIs(t, err, ErrInvalid)
	}
}

func TestDefaultKeyWindow_IsEightHours(t *testing.T) {
	require.Equal(t, 8*3600, DefaultKeyWindow.Seconds())
}
