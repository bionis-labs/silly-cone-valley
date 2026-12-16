package e2e_test

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func TestRealClaude_TheResearcherAnswersAQuestionItPassesTheReportCheckAndTheReviewAndLandsAsAnUntrustedRecord(t *testing.T) {
	requireRealCLI(t, "to run one research task of the researcher against the real claude CLI and your login")
	rr := startRealResearch(t, "scv-e2e-real-research", domain.ContractInput{
		Title:     "How Go contexts time out",
		Objective: "In Go's standard library, what does context.WithTimeout return, what must the caller do with the cancel function it returns, and what error does the context report once the deadline passes?",
		Criteria:  []string{"says what WithTimeout returns and what the caller must do with the cancel function", "says which error a context reports after its deadline passes"},
	})
	rr.awaitDone(t)
	b, taskID, source, root := rr.b, rr.task, rr.source, rr.root

	view, err := b.Task.Get(t.Context(), taskID.String())
	require.NoError(t, err)
	require.Equal(t, "laurie", view.Persona)
	require.True(t, strings.HasPrefix(view.Record, "research/"), view.Record)
	t.Logf("the researcher needed %d attempts", view.Attempts)
	logResearchRuns(t, b, taskID)
	receipts, err := b.Task.Receipts(t.Context(), taskID.String())
	require.NoError(t, err)
	passed := map[string]bool{}
	for _, r := range receipts {
		if r.Verdict == "pass" {
			passed[r.Gate] = true
		}
		for _, e := range r.Evidence {
			t.Logf("receipt %s %s: %s", r.Gate, r.Verdict, strings.ReplaceAll(e.Summary, "\n", " | "))
		}
		if r.Review != nil {
			t.Logf("review %s: %s", r.Review.Verdict, r.Review.Reasoning)
			for _, c := range r.Review.Categories {
				t.Logf("  category %s: %s", c.Category, c.Result)
			}
			for _, f := range r.Review.Findings {
				t.Logf("  finding [%s] %s %s:%d %s", f.Severity, f.Category, f.Path, f.Line, f.Text)
			}
		}
	}
	for _, gate := range []string{"guard", "checklist", "artifact", "review"} {
		require.True(t, passed[gate], "the gate %s passed on the report's commit, got %v", gate, passed)
	}

	recordFile := filepath.Join(root, "vault", filepath.FromSlash(view.Record)+".md")
	data, err := os.ReadFile(recordFile)
	require.NoError(t, err, "the record is in the vault")
	t.Logf("%s:\n%s", view.Record, data)
	require.Contains(t, string(data), "untrusted: \"true\"")
	require.Contains(t, string(data), "author: \"laurie\"")
	_, body, found := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	require.True(t, found)
	_, err = domain.ParseResearchMarkdown(strings.TrimSpace(body))
	require.NoError(t, err, "the body is the engine's own report format")
	require.Empty(t, shell(t, source, "git", "for-each-ref", "--format=%(refname)", "refs/heads/scv"), "nothing reached the owner's repository")
}

type realResearch struct {
	b      *bridges.Bridges
	store  *memory.Store
	task   domain.TaskID
	source string
	root   string
	log    string
}

func startRealResearch(t *testing.T, folder string, contract domain.ContractInput, opts ...bridges.Option) realResearch {
	t.Helper()
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	source := filepath.Join(base, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))
	shell(t, source, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, source, "git", "config", "user.name", "Owner")
	shell(t, source, "git", "config", "user.email", "owner@example.com")
	writeFile(t, source, "go.mod", realGoalModule)
	writeFile(t, source, "tiny.go", realGoalSource)
	writeFile(t, source, "README.md", realGoalReadme)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, folder)
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	store := memory.NewStore()
	logFile := filepath.Join(base, "engine.log")
	logOut, err := os.Create(logFile)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, logOut.Close()) })
	logger := slog.New(slog.NewJSONHandler(logOut, &slog.HandlerOptions{Level: slog.LevelInfo}))
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), logger, append([]bridges.Option{bridges.WithStore(store)}, opts...)...)
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	t.Cleanup(func() { logRunsOfTheGoal(t, b) })
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	projectID, err := domain.ParseProjectID(project.ID)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	rootBase, err := b.Git.BaseCommit(t.Context(), mustRepo(t, source), branch)
	require.NoError(t, err)

	goalID := domain.GoalID(newUUID(t))
	brief, _ := domain.ParseBrief("Answer one research question")
	submitted, events := domain.SubmitGoal(goalID, projectID, brief, []domain.RootCommit{{Root: domain.RootID(project.Roots[0].ID), Commit: rootBase}}, time.Now())
	require.NoError(t, store.SaveGoal(t.Context(), submitted, events...))
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "One question.", Items: []domain.PlanItemInput{{Key: "question", Kind: "research", Role: "researcher", Size: "S", Contract: contract, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}}}})
	require.NoError(t, err)
	taskID := domain.TaskID(newUUID(t))
	_, err = store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		proposed, e1, err := g.Propose(plan, time.Now())
		if err != nil {
			return g, nil, err
		}
		approved, e2, err := proposed.Approve([]domain.TaskID{taskID}, time.Now())
		return approved, append(e1, e2...), err
	})
	require.NoError(t, err)
	item := plan.Items()[0]
	created, createdEvents, err := domain.CreateGoalTask(taskID, projectID, goalID, nil, item.Role(), item.Kind(), item.Size(), 0, item.Contract(), time.Now())
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), created, createdEvents...))
	return realResearch{b: b, store: store, task: taskID, source: source, root: root, log: logFile}
}

func (rr realResearch) awaitDone(t *testing.T) {
	t.Helper()
	started := time.Now()
	var last string
	eventually.Until(t, func() bool {
		view, err := rr.b.Task.Get(t.Context(), rr.task.String())
		require.NoError(t, err)
		require.Empty(t, view.Blocker, "the researcher reported a block: %s", view.Blocker)
		require.Empty(t, view.Stalled, "a check stalled: %s", view.Stalled)
		require.NotEqual(t, "frozen", view.State)
		if now := fmt.Sprintf("%s a%d by %s", view.State, view.Attempts, view.Persona); now != last {
			last = now
			t.Logf("%s: %s", time.Since(started).Round(time.Second), now)
		}
		return view.State == "done"
	}, 20*time.Minute, 2*time.Second, "the research task did not reach done; the logged states show where it stopped")
}

func logResearchRuns(t *testing.T, b *bridges.Bridges, taskID domain.TaskID) {
	t.Helper()
	desk, err := b.Run.Snapshot(t.Context())
	require.NoError(t, err)
	submits := 0
	for _, r := range desk.Runs {
		if r.PersonaID != "laurie" {
			continue
		}
		detail, err := b.Run.Detail(t.Context(), r.ID, 0, 1000)
		require.NoError(t, err)
		for _, e := range detail.Events {
			switch ev := e.Event.(type) {
			case domain.RunInitValidated:
				t.Logf("laurie's run %s announced the tools %v, detached %v", r.ID[:8], ev.Tools, r.Detached)
				for _, tool := range ev.Tools {
					require.True(t, tool == "WebSearch" || strings.HasPrefix(tool, domain.GatewayToolPrefix), "WebSearch is the one built-in tool of a research run, got %s", tool)
				}
			case domain.ToolRequested:
				t.Logf("  tool %s: %s", ev.Tool, ev.Verdict)
				if ev.Tool == domain.GatewayToolPrefix+"research_submit" {
					submits++
				}
			}
		}
		require.True(t, r.Detached)
		require.False(t, r.Resumes)
		require.Empty(t, detail.Run.Approvals)
	}
	t.Logf("research_submit was called %d times, so the engine refused %d reports before the one that passed", submits, submits-1)
}
