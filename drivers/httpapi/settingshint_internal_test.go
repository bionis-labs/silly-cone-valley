package httpapi

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSettingsSet_TheHintNamesEveryLiveKey(t *testing.T) {
	_, err := settingsCommands["settings.set"].build(&Server{}, commandRequest{Type: "settings.set", Payload: []byte(`{"nope":1}`)})

	require.Error(t, err)
	for _, key := range domain.LiveKeys() {
		require.Contains(t, err.Error(), string(key))
	}
}
