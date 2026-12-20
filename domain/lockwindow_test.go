package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseLockWindow_OnlyTheFiveChoicesAreKept(t *testing.T) {
	for _, seconds := range []int{0, 3600, 28800, 86400, 604800} {
		window, err := ParseLockWindow(seconds)
		require.NoError(t, err)
		require.Equal(t, seconds, window.Seconds())
	}
	for _, seconds := range []int{-1, 1, 60, 7200, 2592000} {
		_, err := ParseLockWindow(seconds)
		require.ErrorIs(t, err, ErrInvalid)
	}
}

func TestDefaultLockWindow_IsEightHours(t *testing.T) {
	require.Equal(t, 8*3600, DefaultLockWindow.Seconds())
}

func TestParseLockWindow_ARefusalNamesTheChoices(t *testing.T) {
	_, err := ParseLockWindow(90)
	require.ErrorContains(t, err, "90 seconds is not one of the choices: every open, 1 hour, 8 hours, 24 hours or 7 days.")
}
