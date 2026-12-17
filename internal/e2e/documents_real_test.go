package e2e_test

import (
	"fmt"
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

func TestRealClaude_TheArchitectWritesAContractAsADocumentTaskItPassesTheDocumentChecksAndTheReviewAndMergesIntoTheGoalBranch(t *testing.T) {
	requireRealCLI(t, "to run one document task of the architect against the real claude CLI and your login")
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
	writeFile(t, source, "tiny_test.go", realGoalTest)
	writeFile(t, source, "README.md", realGoalReadme)
	shell(t, source, "git", "add", ".")
	shell(t, source, "git", "commit", "--quiet", "-m", "base")

	root := filepath.Join(base, "scv-e2e-real-documents")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), realConfig(root, realHome, env), testLogger(), bridges.WithStore(store))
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
	brief, _ := domain.ParseBrief("Write the contract of the Add function")
	submitted, events := domain.SubmitGoal(goalID, projectID, brief, []domain.RootCommit{{Root: domain.RootID(project.Roots[0].ID), Commit: rootBase}}, time.Now())
	require.NoError(t, store.SaveGoal(t.Context(), submitted, events...))
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "One document.", Items: []domain.PlanItemInput{{
		Key: "contract", Kind: "document", Role: "architect", Size: "S",
		Contract: domain.ContractInput{
			Title:     "Write the contract of Add",
			Objective: "Write docs/contract.md, a short contract (at most 40 lines) for the Add function of this package. Read tiny.go and tiny_test.go first so that every statement is true. Link to the README with a relative link.",
			Criteria:  []string{"docs/contract.md says what Add takes and what it returns, and it is true of tiny.go", "docs/contract.md links to the README with a relative Markdown link"},
			Scope:     []string{"docs/**"},
		},
		Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}}})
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
	started := time.Now()

	var last string
	eventually.Until(t, func() bool {
		view, err := b.Task.Get(t.Context(), taskID.String())
		require.NoError(t, err)
		require.Empty(t, view.Blocker, "the architect reported a block: %s", view.Blocker)
		require.Empty(t, view.Stalled, "a check stalled: %s", view.Stalled)
		require.NotEqual(t, "frozen", view.State)
		if now := fmt.Sprintf("%s a%d by %s", view.State, view.Attempts, view.Persona); now != last {
			last = now
			t.Logf("%s: %s", time.Since(started).Round(time.Second), now)
		}
		return view.State == "done"
	}, 20*time.Minute, 2*time.Second, "the document task did not reach done; the logged states show where it stopped")

	view, err := b.Task.Get(t.Context(), taskID.String())
	require.NoError(t, err)
	require.Equal(t, "richard", view.Persona)
	t.Logf("the architect needed %d attempts", view.Attempts)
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
		require.True(t, passed[gate], "the gate %s passed on the architect's commit, got %v", gate, passed)
	}

	checkout := filepath.Join(base, "result")
	shell(t, base, "git", "clone", "--quiet", "--branch", submitted.Branch().String(), source, checkout)
	document, err := os.ReadFile(filepath.Join(checkout, "docs", "contract.md"))
	require.NoError(t, err, "the document is on the goal branch")
	t.Logf("docs/contract.md:\n%s", document)
	require.Contains(t, string(document), "Add")
	require.Equal(t, "", shell(t, checkout, "git", "diff", "--name-only", rootBase.String(), "--", ":!docs"), "only documents changed")
}
