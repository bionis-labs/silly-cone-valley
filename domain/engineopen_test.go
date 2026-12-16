package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestErrEngineNotRunningTellsTheOwnerToStartTheAppOnTheMac(t *testing.T) {
	require.Contains(t, domain.ErrEngineNotRunning.Error(), "Start it there")
}
