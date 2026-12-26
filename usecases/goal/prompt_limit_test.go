package goal_test

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const lastRule = "When it accepts, stop: the owner decides."

const leftOut = "The data that comes with this goal (check logs or schedule readings) did not fit here, so read the failing checks or the watched file yourself."

var markedLine = regexp.MustCompile(`(?m)^===== (.+) (\S+) (BEGIN|END) =====$`)

func requireRunnable(t *testing.T, prompt string) {
	t.Helper()
	t.Log("runes", utf8.RuneCountInString(prompt))
	require.LessOrEqual(t, utf8.RuneCountInString(prompt), 200000)
	_, err := domain.ParsePrompt(prompt)
	require.NoError(t, err, "%d runes", utf8.RuneCountInString(prompt))
	require.True(t, strings.HasSuffix(strings.TrimSpace(prompt), lastRule), prompt[max(0, len(prompt)-300):])
	open := map[string]int{}
	for _, m := range markedLine.FindAllStringSubmatch(prompt, -1) {
		if m[3] == "BEGIN" {
			open[m[1]+m[2]]++
		} else {
			open[m[1]+m[2]]--
		}
	}
	for block, left := range open {
		require.Zero(t, left, "the marked block %s is cut", block)
	}
	for _, block := range fencedBlocks(t, prompt) {
		require.NotContains(t, block.body, block.marks)
	}
}

func checkLogs(n, runes int) domain.CheckLogs {
	var checks []domain.PullCheck
	for i := range n {
		checks = append(checks, domain.PullCheck{Name: fmt.Sprintf("check %d", i), Log: strings.Repeat("l", runes)})
	}
	return domain.CheckLogsOf(checks)
}

func sentBack(t *testing.T, g domain.Goal) domain.Goal {
	t.Helper()
	g, _, err := g.Propose(thirtyItemPlan(t), at)
	require.NoError(t, err)
	g, _, err = g.SendBack("OWNER-NOTE "+strings.Repeat("n", 9980), at)
	require.NoError(t, err)
	return g
}

func treeOf(lines, width int) []string {
	var tree []string
	for range lines {
		tree = append(tree, strings.Repeat("d", width))
	}
	return tree
}

func largestPrompt(t *testing.T, g domain.Goal) string {
	t.Helper()
	var roots []domain.Root
	for i := range 40 {
		roots = append(roots, root(t, fmt.Sprintf("r%02d-%s", i, strings.Repeat("x", 36)), "/"+strings.Repeat("f", 400), strings.Repeat("b", 200)))
	}
	past := pastDecisions(12, strings.Repeat("t", 500))
	for i := range past {
		past[i].ID = "decisions/" + strings.Repeat("x", 40) + "-" + strconv.Itoa(i)
	}
	summary := goal.RepoSummary{Tree: treeOf(400, 500), Readme: strings.Repeat("r", 20000)}
	return goal.BuildHostPrompt(g, strings.Repeat("N", 500), roots, summary, fullFloor(t), domain.Hirable(nil, nil), everyRoleLoaded(), past...)
}

func requireWholeFixedParts(t *testing.T, prompt string) {
	t.Helper()
	requireRunnable(t, prompt)
	for _, want := range []string{"This project has 40 roots", "Who is on the floor now", "OWNER-NOTE " + strings.Repeat("n", 9980), "The earlier plan:", decidedHeading, "Rules of a plan:"} {
		require.Contains(t, prompt, want)
	}
	for i := range 30 {
		require.Contains(t, prompt, "\nt"+strconv.Itoa(i)+" (S) ")
	}
}

func TestHostPromptWithCheckLogsAndASentBackPlanCanStillRun(t *testing.T) {
	g := sentBack(t, newGoal(t, "Make the failing checks pass.").WithCheckLogs(checkLogs(3, 6000)))

	prompt := goal.BuildHostPrompt(g, "Demo", nil, goal.RepoSummary{Tree: treeOf(60, 60), Readme: strings.Repeat("r", 200)}, fullFloor(t), nil, nil)

	requireRunnable(t, prompt)
	require.Contains(t, prompt, string(g.CheckLogs()))
}

func TestHostPromptLeavesCheckLogsOutWholeWhenNothingElseMakesRoom(t *testing.T) {
	g := sentBack(t, newGoal(t, strings.Repeat("b", 50000)).WithCheckLogs(checkLogs(80, 6000)))

	prompt := largestPrompt(t, g)

	requireWholeFixedParts(t, prompt)
	require.Contains(t, prompt, leftOut)
	require.NotContains(t, prompt, "CHECK LOG")
}

func TestHostPromptOfAScheduledGoalAtItsLimitsCanRun(t *testing.T) {
	brief, err := domain.ParseBrief(("Scheduled: " + strings.Repeat("s", 200) + "\n" + strings.Repeat("b", 50000))[:50000])
	require.NoError(t, err)
	id, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	g, _ := domain.SubmitScheduledGoal(id, projectUID, brief, []domain.RootCommit{{Root: "repo", Commit: hash(7)}}, "7c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", at, nil)
	data := "\nWhat the schedule read.\n===== SCHEDULE DATA 1a2b BEGIN =====\n" + strings.Repeat("v", 3850) + "\n===== SCHEDULE DATA 1a2b END =====\n"
	g = sentBack(t, g.WithCheckLogs(domain.CheckLogs(data)))

	prompt := largestPrompt(t, g)

	requireWholeFixedParts(t, prompt)
	require.Contains(t, prompt, brief.String())
}

func TestHostPromptOfAnIssueGoalAtItsLimitsKeepsTheWholeMarkedBrief(t *testing.T) {
	brief, err := domain.ParseBrief(strings.Repeat("b", 50000))
	require.NoError(t, err)
	id, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	g, _ := domain.SubmitGoalFromIssue(id, projectUID, brief, []domain.RootCommit{{Root: "repo", Commit: hash(7)}}, domain.IssueRef{Repo: "o/r", Number: 7}, at, nil)
	g = sentBack(t, g.WithCheckLogs(checkLogs(3, 6000)))

	prompt := largestPrompt(t, g)

	requireWholeFixedParts(t, prompt)
	require.Contains(t, prompt, "===== ISSUE ")
	require.Contains(t, prompt, strings.Repeat("b", 50000))
}

func TestHostPromptShortensTheReadmeFirstAndKeepsTheDecisions(t *testing.T) {
	g := sentBack(t, newGoal(t, strings.Repeat("b", 1800)))
	tree := treeOf(14, 90)
	past := pastDecisions(10, strings.Repeat("t", 60))
	bare := goal.BuildHostPrompt(g, "Demo", nil, goal.RepoSummary{Tree: tree}, fullFloor(t), nil, nil, past...)
	g = g.WithCheckLogs(domain.CheckLogs("\n" + strings.Repeat("v", 200000-utf8.RuneCountInString(bare)-600) + "\n"))

	prompt := goal.BuildHostPrompt(g, "Demo", nil, goal.RepoSummary{Tree: tree, Readme: strings.Repeat("r", 20000)}, fullFloor(t), nil, nil, past...)

	requireRunnable(t, prompt)
	require.Contains(t, prompt, string(g.CheckLogs()))
	require.Contains(t, prompt, strings.Join(tree, "\n"))
	require.Contains(t, prompt, "(decisions/d09)")
	require.Contains(t, prompt, "README.md, the first part:")
	readme := len(regexp.MustCompile("r{50,}").FindString(prompt))
	require.Greater(t, readme, 100)
	require.Less(t, readme, 1000)
}

func TestHostPromptOfAProjectWithNoRepositorySummaryAlwaysRuns(t *testing.T) {
	plan := thirtyItemPlan(t)
	past := pastDecisions(10, strings.Repeat("t", 100))
	floor := fullFloor(t)
	for length := 1; length <= 50000; length += 500 {
		g := newGoal(t, strings.Repeat("b", length)).WithCheckLogs(checkLogs(3, 1500))
		g, _, err := g.Propose(plan, at)
		require.NoError(t, err)
		g, _, err = g.SendBack(strings.Repeat("n", 9990), at)
		require.NoError(t, err)

		prompt := goal.BuildHostPrompt(g, "Demo", nil, goal.RepoSummary{}, floor, domain.Hirable(nil, nil), everyRoleLoaded(), past...)

		require.LessOrEqual(t, utf8.RuneCountInString(prompt), 200000, "brief of %d", length)
		_, err = domain.ParsePrompt(prompt)
		require.NoError(t, err, "brief of %d", length)
	}
}
