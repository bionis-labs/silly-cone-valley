package domain_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type webAddressCase struct {
	Address string `json:"address"`
	PadTo   int    `json:"pad_to"`
	Opens   bool   `json:"opens"`
}

func (c webAddressCase) written() string {
	return c.Address + strings.Repeat("a", max(0, c.PadTo-len(c.Address)))
}

func TestParseWebAddress_AgreesWithTheGoldenListThePageOffersOpenButtonsFrom(t *testing.T) {
	raw, err := os.ReadFile("testdata/web_addresses.json")
	require.NoError(t, err)
	var cases []webAddressCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.Greater(t, len(cases), 50)
	for _, c := range cases {
		_, err := domain.ParseWebAddress(c.written())

		require.Equal(t, c.Opens, err == nil, "%q (%d bytes): %v", c.Address, len(c.written()), err)
	}
}
