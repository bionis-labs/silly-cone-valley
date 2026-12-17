package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseAppVersion_ReadsThreeNumbersWithOrWithoutTheV(t *testing.T) {
	for text, want := range map[string]string{"0.1.14": "0.1.14", "v0.1.14": "0.1.14", " v10.0.2 ": "10.0.2"} {
		got, err := domain.ParseAppVersion(text)
		require.NoError(t, err, text)
		require.Equal(t, want, got.String())
	}
}

func TestParseAppVersion_RefusesAnythingElse(t *testing.T) {
	for _, text := range []string{"", "dev", "0.1", "0.1.14.2", "0.1.x", "0.1.14-rc1", "0.01.14", "-1.0.0"} {
		_, err := domain.ParseAppVersion(text)
		require.ErrorIs(t, err, domain.ErrInvalid, text)
	}
}

func TestAppVersion_NewerComparesNumbersNotText(t *testing.T) {
	older, _ := domain.ParseAppVersion("0.1.9")
	newer, _ := domain.ParseAppVersion("0.1.14")
	bigger, _ := domain.ParseAppVersion("1.0.0")
	require.True(t, newer.Newer(older))
	require.False(t, older.Newer(newer))
	require.False(t, newer.Newer(newer))
	require.True(t, bigger.Newer(newer))
}
