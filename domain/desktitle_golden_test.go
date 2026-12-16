package domain_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/norm"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type titleCase struct {
	Title   string  `json:"title"`
	Stored  *string `json:"stored"`
	Refused string  `json:"refused"`
}

func TestParseJobTitle_AgreesWithTheGoldenListThePageChecksItsOwnRulesAgainst(t *testing.T) {
	raw, err := os.ReadFile("testdata/title_cases.json")
	require.NoError(t, err)
	var cases []titleCase
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.Greater(t, len(cases), 50)
	accepted, refused := 0, 0
	for _, c := range cases {
		title, err := domain.ParseJobTitle(norm.NFC.String(c.Title))
		if c.Refused != "" {
			refused++
			ve, ok := err.(*domain.ValidationError)
			require.True(t, ok, "%q should be refused", c.Title)
			require.Equal(t, c.Refused, ve.Reason, "%q", c.Title)
			continue
		}
		accepted++
		require.NoError(t, err, "%q", c.Title)
		require.NotNil(t, c.Stored)
		require.Equal(t, *c.Stored, title.String(), "%q", c.Title)
	}
	require.Greater(t, accepted, 10)
	require.Greater(t, refused, 40)
}
