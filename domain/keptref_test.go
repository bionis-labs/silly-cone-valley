package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestKeptTaskOf_ReadsTheTaskOfAKeptRefAndOfItsNumberedSiblingsOnly(t *testing.T) {
	id := domain.TaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	for ref, want := range map[string]bool{
		domain.KeptRef(id):                    true,
		domain.KeptRef(id) + "-2":             true,
		domain.KeptRef(id) + "-x":             false,
		domain.KeptRefPrefix + "not-a-task":   false,
		domain.KeptRefPrefix + "not-a-task-2": false,
		domain.ReportRef(id):                  false,
	} {
		got, ok := domain.KeptTaskOf(ref)

		require.Equal(t, want, ok, ref)
		if want {
			require.Equal(t, id, got, ref)
		}
	}
}
