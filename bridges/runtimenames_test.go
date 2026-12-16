package bridges_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRuntimeNames_TheConfigListsEveryRuntimeTheDomainKnows(t *testing.T) {
	var kinds []string
	for _, kind := range domain.RuntimeKinds {
		kinds = append(kinds, string(kind))
	}
	require.Equal(t, kinds, config.RuntimeNames)
}
