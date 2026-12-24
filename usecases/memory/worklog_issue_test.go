package memory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type issueGoal struct{}

func (issueGoal) List(context.Context) (goal.GoalList, error) {
	return goal.GoalList{Goals: []goal.GoalView{{ID: "g1", Brief: "A stranger's title", Issue: domain.IssueRef{Repo: "o/r", Number: 7}}}}, nil
}

func (issueGoal) GoalHistory(context.Context, domain.GoalID, uint64, int) ([]feed.Entry, error) {
	return []feed.Entry{{Event: domain.GoalSubmitted{}}}, nil
}

type noRooms struct{}

func (noRooms) Rooms(context.Context, room.Filter) (room.List, error) { return room.List{}, nil }

func TestWorkLog_AnIssueGoalIsNamedByItsIssueNotByAStrangersWords(t *testing.T) {
	log := memory.WorkLog{Goals: issueGoal{}, Histories: issueGoal{}, Rooms: noRooms{}}

	entries, err := log.Entries(t.Context(), "erlich", domain.RoleHost)

	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "GitHub issue o/r#7", entries[0].Subject)
}
