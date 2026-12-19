package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseOwnerColours_SixHexDigits_KeepsThemInLowerCase(t *testing.T) {
	colours, err := domain.ParseOwnerColours("#E8590C", "#3be3ff", "night")
	require.NoError(t, err)
	assert.Equal(t, "#e8590c", colours.Primary())
	assert.Equal(t, "#3be3ff", colours.Accent())
	assert.Equal(t, "night", colours.Theme())
}

func TestParseOwnerColours_AnythingElse_IsRefused(t *testing.T) {
	for _, bad := range []string{"", "#fff", "e8590c", "#e8590g", "#e8590c00", "red", "#e8590c; rm -rf /"} {
		_, err := domain.ParseOwnerColours(bad, "#3be3ff", "system")
		assert.Error(t, err, "primary %q", bad)
		_, err = domain.ParseOwnerColours("#e8590c", bad, "system")
		assert.Error(t, err, "accent %q", bad)
	}
}

func TestParseOwnerColours_AThemeThatIsNotOneOfThree_IsRefused(t *testing.T) {
	for _, bad := range []string{"", "dark", "Night", "light"} {
		_, err := domain.ParseOwnerColours("#e8590c", "#3be3ff", bad)
		assert.Error(t, err, "theme %q", bad)
	}
}
