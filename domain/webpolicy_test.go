package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseWebFetchInput_ReadsTheAddressAndTheOffsetTheWayRecordsReadReadsItsOwn(t *testing.T) {
	got, err := domain.ParseWebFetchInput([]byte(`{"url":"https://example.org/x","offset":10000}`))
	require.NoError(t, err)
	require.Equal(t, domain.WebFetchInput{URL: "https://example.org/x", Offset: 10000}, got)
	plain, err := domain.ParseWebFetchInput([]byte(`{"url":"https://example.org/x"}`))
	require.NoError(t, err)
	require.Zero(t, plain.Offset)
	_, err = domain.ParseWebFetchInput([]byte(`{"url":"https://example.org/x","offset":1.5}`))
	require.ErrorIs(t, err, domain.ErrInvalid)
}
