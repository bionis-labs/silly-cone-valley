package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/standup"
)

type busyDay struct{}

func (busyDay) Gather(_ context.Context, w standup.Window) (standup.Gathered, error) {
	at := w.Since.Add(time.Hour)
	return standup.Gathered{
		Needs: []standup.Need{
			{At: at, Kind: standup.NeedPlan, ID: "goal-b", Title: "Add search to the docs"},
			{At: at, Kind: standup.NeedPushGoal, ID: "goal-a", Title: "Add a rate limit to the public API"},
			{At: at, Kind: standup.NeedBlocked, ID: "task-7", Title: "Wire the limiter", Detail: "the staging key is missing"},
			{At: at, Kind: standup.NeedApproval, ID: "approval-1", Title: "Bash", Persona: "Dinesh"},
		},
		Shipped: []standup.Delivery{{
			At: at, Goal: true, ID: "goal-c", Title: "Fix the login redirect", Branch: "scv/goal-c", Landings: []standup.Landing{{Root: "api", PullRequest: "https://github.com/acme/api/pull/7"}},
			Tasks: []standup.DeliveredTask{
				{ID: "task-1", Title: "Write the redirect fix", Receipts: []standup.Receipt{{ID: "rc-1a", Gate: "clean", Passed: true}, {ID: "rc-1b", Gate: "review", Passed: true}}},
				{ID: "task-2", Title: "Cover it with a test", Receipts: []standup.Receipt{{ID: "rc-2a", Gate: "clean", Passed: true}}},
			},
		}},
		Progress: []standup.Progress{
			{ID: "goal-d", Goal: true, Title: "Migrate the sessions table", State: "building", Done: 1, Total: 3},
			{ID: "task-4", Title: "Document the limit", State: "active", Persona: "Dinesh", Attempt: 1},
		},
		Risks: []standup.Risk{{At: at, Kind: standup.RiskRetry, ID: "task-5", Title: "Move the config", Attempt: 2}},
		Usage: standup.Usage{Runs: 14, Turns: 41, InputTokens: 380000, OutputTokens: 52000, LimitPauses: 1, Lane: standup.LaneOpen},
	}, nil
}

type wallClock struct{}

func (wallClock) Now() time.Time                         { return time.Now() }
func (wallClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

func TestRealClaude_ThreeLedesOnASeededBusyDayAreEachOneSentenceOfAtMostFortyWords(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	root := filepath.Join(base, "scv-e2e-real-lede")
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	b.Records.Start()
	<-b.Records.Ready()
	svc := standup.New(busyDay{}, b.Records, wallClock{}).WithLede(b.Lede()).WithLedeWait(3 * time.Minute).WithLogger(testLogger())

	for i := range 3 {
		result, err := svc.WriteScheduled(t.Context())
		require.NoError(t, err)
		written, err := b.Records.Get(t.Context(), result.RecordID)
		require.NoError(t, err)
		first, _, _ := strings.Cut(written.Body, "\n\n")
		require.True(t, strings.HasPrefix(first, "> Erlich: "), "run %d: the standup has no lede, the host's answer was refused or never came: %q", i+1, first)
		sentence := strings.TrimPrefix(first, "> Erlich: ")
		t.Logf("lede %d (%d words): %s", i+1, len(strings.Fields(sentence)), sentence)
		require.LessOrEqual(t, len(strings.Fields(sentence)), 40)
		require.Regexp(t, `(?i)\b(4|four)\b`, sentence, "run %d: four things need the owner and the lede must say so", i+1)
		for _, clause := range regexp.MustCompile(`[,;:.]`).Split(strings.ToLower(sentence), -1) {
			if strings.Contains(clause, "blocked") {
				require.NotContains(t, clause, "goal", "run %d: the blocked item is a task: %q", i+1, clause)
			}
			if strings.Contains(clause, "approval") {
				require.NotContains(t, clause, "task", "run %d: an approval is a request to use a tool: %q", i+1, clause)
			}
		}
	}

	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	require.Len(t, desk.Runs, 3)
	for _, r := range desk.Runs {
		t.Cleanup(func() { removeCliFolders(t, realHome, r.Workspace) })
		require.Equal(t, "haiku", r.Model)
	}
}
