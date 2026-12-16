package domain_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestNeedsConfirmation_AddingMovingOrRemovingARootNeedsNoConfirmation(t *testing.T) {
	for _, command := range []string{"project.root_add", "project.root_set", "project.root_remove"} {
		require.False(t, domain.NeedsConfirmation(command, domain.GuardFacts{}), command)
		require.False(t, domain.IsGuarded(command), command)
	}
}

func TestConfirm_APushOfAnyNumberOfRootsNamesEveryRoot(t *testing.T) {
	long := strings.Repeat("Pied Piper compression ", 10)
	for _, count := range []int{2, 9, 30, 200} {
		roots := make([]string, count)
		for i := range roots {
			roots[i] = fmt.Sprintf("%s%03d", strings.Repeat("r", 37), i)
		}
		facts := domain.ConfirmFacts{Project: long, Branch: long, Brief: long, Task: long, Roots: roots}
		for _, command := range []string{"goal.ship", "task.approve"} {
			got := domain.Confirm(command, facts)

			require.Equal(t, count, strings.Count(got, "“"+strings.Repeat("r", 37)), "%s, %d roots", command, count)
		}
	}
	two := domain.Confirm("goal.ship", domain.ConfirmFacts{Project: "P", Branch: "b", Brief: "x", Roots: []string{"api", "web"}})
	require.Contains(t, two, "each of its roots “api” and “web” to that root's remote")
}
