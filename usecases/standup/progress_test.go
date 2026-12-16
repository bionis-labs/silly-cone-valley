package standup_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

func progressFacts() standup.Facts {
	facts := emptyFacts()
	facts.Progress = []standup.Progress{
		{Goal: true, ID: "goal-a", Title: "Code only", State: "running", Done: 1, Total: 3},
		{Goal: true, ID: "goal-b", Title: "Research only", State: "running", Done: 1, Published: 1, Research: 2, Total: 2},
		{Goal: true, ID: "goal-c", Title: "Both, none done", State: "running", Research: 1, Total: 4},
		{Goal: true, ID: "goal-d", Title: "Both, some done", State: "running", Done: 2, Published: 1, Research: 2, Total: 4},
		{Goal: true, ID: "goal-e", Title: "Code done, research cancelled", State: "running", Done: 1, Cancelled: 1, Total: 2},
		{Goal: true, ID: "goal-f", Title: "Research done, code cancelled", State: "running", Done: 1, Published: 1, Research: 1, Cancelled: 1, Total: 2},
	}
	return facts
}

func TestRender_AGoalWithResearchCountsItsTasksAsPublishedOrDoneAndNeverAllAsMerged(t *testing.T) {
	_, body := standup.Render(progressFacts())

	golden(t, "render_progress_research.md", body)
	progress := section(body, "In progress")
	for goal, want := range map[string]string{
		"goal-a": "1 of 3 tasks merged.",
		"goal-b": "1 of 2 tasks published.",
		"goal-c": "0 of 4 tasks done.",
		"goal-d": "2 of 4 tasks done: 1 merged, 1 published.",
		"goal-e": "1 of 2 tasks merged.",
		"goal-f": "1 of 2 tasks published.",
	} {
		line := ""
		for _, l := range strings.Split(progress, "\n") {
			if strings.HasPrefix(l, "- Goal "+goal+":") {
				line = l
			}
		}
		require.True(t, strings.HasSuffix(line, want), "%s: %q", goal, line)
	}
}
