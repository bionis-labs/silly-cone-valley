package sshtunnel

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

func TestNoEngineTextIsWhatTheEnginePrints(t *testing.T) {
	require.Contains(t, enginerun.ErrNotRunning.Error(), noEngineText)
}
