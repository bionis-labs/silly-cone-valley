package thread_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func TestThread_EveryRoleThatTakesTasksGetsItsTaskCardsAndTheOthersGetNone(t *testing.T) {
	card := thread.TaskCard{Seq: 3, Task: "t1", Title: "Write the contract", State: "done"}
	all := fakeTasks{cards: map[domain.Role][]thread.TaskCard{}}
	for _, role := range []domain.Role{domain.RoleHost, domain.RoleArchitect, domain.RolePM, domain.RoleBuilder, domain.RoleQA, domain.RoleReviewer, domain.RoleResearcher, domain.RoleLegal, domain.RoleGrowth, domain.RoleDevops, domain.RoleUX} {
		all.cards[role] = []thread.TaskCard{card}
	}
	for persona, wantCards := range map[string]bool{
		"richard": true, "dinesh": true, "gilfoyle": true, "laurie": true,
		"jared": true, "jianyang": true, "russ": true, "laflamme": true, "john": true, "monica": true,
		"erlich": false,
	} {
		r := newRig(t)
		r.svc.WithTasks(all)

		view, err := r.svc.Thread(t.Context(), persona)

		require.NoError(t, err, persona)
		if wantCards {
			require.Equal(t, []string{thread.ItemTask}, kinds(view.Items), persona)
		} else {
			require.Empty(t, view.Items, persona)
		}
	}
}
