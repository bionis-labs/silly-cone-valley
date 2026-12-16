package e2e_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestHostWalk_ASecondGoalIsPlannedWithTheLoadTheFirstGoalAlreadyPutOnTheBuilders(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	first := w.submitGoal(t)
	proposed := w.awaitGoal(t, first.ID, "proposed")
	approved, err := w.b.Goal.Approve(t.Context(), proposed.ID)
	require.NoError(t, err)
	w.floorOf(approved).awaitLive(t, "alpha")

	second, err := w.b.Goal.Submit(t.Context(), w.project, "Second project's goal: add a changelog")
	require.NoError(t, err)

	w.awaitGoal(t, second.ID, "proposed")
	var prompt string
	eventually.Until(t, func() bool {
		for _, r := range w.hostRecords(t) {
			joined := strings.Join(r.owner, "\n")
			if strings.Contains(joined, "Second project's goal") {
				prompt = joined
			}
		}
		return prompt != ""
	}, time.Minute, 50*time.Millisecond, "the host's run for the second goal carries its prompt")
	line := regexp.MustCompile(`- builder: (\d+) people, (\d+) busy, (\d+) tasks? waiting for one`).FindStringSubmatch(prompt)
	require.NotNil(t, line, "the prompt lists the builders' load")
	people, busyNow := loadNumber(t, line[1]), loadNumber(t, line[2])
	require.GreaterOrEqual(t, busyNow, 1, "alpha is at work")
	require.LessOrEqual(t, busyNow, people)
	require.Contains(t, prompt, "queue behind them")
}

func loadNumber(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	require.NoError(t, err)
	return n
}
