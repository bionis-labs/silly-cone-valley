package handoff_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
)

type goals struct {
	detail goal.Detail
	err    error
}

func (g goals) Detail(context.Context, string) (goal.Detail, error) { return g.detail, g.err }

type told struct {
	mu   sync.Mutex
	sent [][2]string
	err  error
}

func (t *told) tell(_ context.Context, persona domain.PersonaID, text string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sent = append(t.sent, [2]string{persona.String(), text})
	return t.err
}

func ready() goal.Detail {
	return goal.Detail{
		Goal: goal.GoalView{
			ID: "g1", Brief: "Turn the Lovable PoC into an internal tool, in Spanish", State: string(domain.GoalStateReadyToShip), Branch: "scv/goal-g1",
			Tasks: []goal.TaskProgress{{Title: "Design the tool", Kind: "code"}, {Title: "Local server with the API", Kind: "code"}},
		},
		Tasks: []goal.TaskDetail{
			{TaskProgress: goal.TaskProgress{Title: "Design the tool", Kind: "code"}, Review: &goal.ReviewSummary{Verdict: "approved"}},
			{TaskProgress: goal.TaskProgress{Title: "Local server with the API", Kind: "code"}, Review: &goal.ReviewSummary{Verdict: "approved"}},
		},
		Ship: &goal.ShipCard{Roots: []string{"app"}, Diff: &goal.DiffStats{Total: 84, Added: 12827, Removed: 3, Files: []goal.DiffFile{{Path: "README.md"}, {Path: "server/main.py"}}}},
	}
}

func TestPrompt_AReadyGoalAsksTheHostForAShortHandOffThatSaysHowToTryItAndWhatApprovingDoes(t *testing.T) {
	text := handoff.Prompt(ready())

	require.True(t, strings.HasPrefix(text, handoff.PromptMarker+"\n"))
	for _, want := range []string{"Turn the Lovable PoC into an internal tool, in Spanish", "scv/goal-g1", "Design the tool", "Local server with the API", "84 files, +12827 -3", "README.md", "approving the push", "how to try it"} {
		require.Contains(t, text, want)
	}
}

func TestPrompt_AGoalThatNeedsNoPushSaysSoAndNeverTalksOfApproving(t *testing.T) {
	detail := ready()
	detail.Goal.State, detail.Goal.Published, detail.Goal.Branch = string(domain.GoalStateShipped), true, ""
	detail.Ship = &goal.ShipCard{}

	text := handoff.Prompt(detail)

	require.Contains(t, text, "nothing to push")
	require.NotContains(t, text, "approving the push")
}

func TestPrompt_ALongBriefAndALongFileListAreCut(t *testing.T) {
	detail := ready()
	detail.Goal.Brief = strings.Repeat("word ", 2000)
	files := make([]goal.DiffFile, 100)
	for i := range files {
		files[i].Path = "dir/file" + string(rune('a'+i%26)) + ".go"
	}
	detail.Ship.Diff.Files = files

	require.Less(t, len(handoff.Prompt(detail)), 6000)
}

func newService(t *testing.T, g goals, tell *told) *handoff.Service {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	return handoff.New(store, g, tell.tell)
}

func TestFinished_TheHostIsToldInItsConversationWithTheHandOffBrief(t *testing.T) {
	tell := &told{}
	svc := newService(t, goals{detail: ready()}, tell)

	svc.Finished(t.Context(), domain.GoalID("g1"))
	svc.Drain()

	require.Len(t, tell.sent, 1)
	require.Equal(t, "erlich", tell.sent[0][0], "the host of the default team")
	require.Equal(t, handoff.Prompt(ready()), tell.sent[0][1])
}

func TestFinished_ACancelledOrUnreadableGoalOrAFailedSendIsLoggedAndNeverBlocksTheGoal(t *testing.T) {
	for name, tc := range map[string]struct {
		g    goals
		tell *told
	}{
		"the goal cannot be read": {goals{err: errors.New("gone")}, &told{}},
		"the host cannot be told": {goals{detail: ready()}, &told{err: errors.New("busy")}},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newService(t, tc.g, tc.tell)

			svc.Finished(t.Context(), domain.GoalID("g1"))
			svc.Drain()
		})
	}
}

func TestFinished_ATeamWithNoHostIsNotTold(t *testing.T) {
	tell := &told{}
	svc := handoff.New(memory.NewStore(), goals{detail: ready()}, tell.tell)

	svc.Finished(t.Context(), domain.GoalID("g1"))
	svc.Drain()

	require.Empty(t, tell.sent)
}
