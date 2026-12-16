package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseOwnerColours_SixHexDigits_KeepsThemInLowerCase(t *testing.T) {
	colours, err := domain.ParseOwnerColours("#E8590C", "#3be3ff")
	require.NoError(t, err)
	assert.Equal(t, "#e8590c", colours.Primary())
	assert.Equal(t, "#3be3ff", colours.Accent())
}

func TestParseOwnerColours_AnythingElse_IsRefused(t *testing.T) {
	for _, bad := range []string{"", "#fff", "e8590c", "#e8590g", "#e8590c00", "red", "#e8590c; rm -rf /"} {
		_, err := domain.ParseOwnerColours(bad, "#3be3ff")
		assert.Error(t, err, "primary %q", bad)
		_, err = domain.ParseOwnerColours("#e8590c", bad)
		assert.Error(t, err, "accent %q", bad)
	}
}
