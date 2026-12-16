package e2e_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
)

type kindedGoalPage struct {
	Goal struct {
		Plan struct {
			Items []struct {
				Key  string `json:"key"`
				Kind string `json:"kind"`
				Role string `json:"role"`
			} `json:"items"`
		} `json:"plan"`
		Tasks []struct {
			TaskID  string `json:"task_id"`
			Key     string `json:"key"`
			Kind    string `json:"kind"`
			Persona string `json:"persona_id"`
		} `json:"tasks"`
	} `json:"goal"`
}

func gateVerdicts(t *testing.T, w *taskWorld, id domain.TaskID) map[string]string {
	t.Helper()
	receipts, err := w.store.Receipts(t.Context(), id)
	require.NoError(t, err)
	out := map[string]string{}
	for _, r := range receipts {
		out[r.Gate().String()] = string(r.Verdict())
	}
	return out
}

func TestDocumentsWalk_AGoalWithAnArchitectDocumentAndADependentCodeTaskIsPlannedBuiltCheckedReviewedMergedAndShippedInOnePullRequest(t *testing.T) {
	t.Parallel()
	ghDir := t.TempDir()
	writeFile(t, ghDir, "gh", recordingGH)
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	w := newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=documents", "PATH="+ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	a := serveAPI(t, w)
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")

	submitted := a.submit(w)
	proposed := a.awaitGoal(submitted.ID, "proposed")
	require.Equal(t, []string{"contract", "limiter"}, planKeys(proposed.Goal), "step 1: the host proposed a document and a code task")
	var plan kindedGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &plan)
	require.Equal(t, "document", plan.Goal.Plan.Items[0].Kind)
	require.Equal(t, "architect", plan.Goal.Plan.Items[0].Role)
	require.Equal(t, "code", plan.Goal.Plan.Items[1].Kind)

	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	ready := a.awaitGoal(submitted.ID, "ready_to_ship")

	require.Equal(t, 2, ready.Goal.Merged)
	var page kindedGoalPage
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &page)
	ids := map[string]string{}
	personas := map[string]string{}
	kindsOf := map[string]string{}
	for _, tk := range page.Goal.Tasks {
		ids[tk.Key], personas[tk.Key], kindsOf[tk.Key] = tk.TaskID, tk.Persona, tk.Kind
	}
	require.Equal(t, map[string]string{"contract": "document", "limiter": "code"}, kindsOf)
	require.Equal(t, "richard", personas["contract"], "the architect wrote the document")
	require.NotEqual(t, "richard", personas["limiter"])
	require.Equal(t, domain.RoleBuilder, roleOfPersona(t, personas["limiter"]))
	tl := w.timelineOf(t, submitted.ID, ids)
	integration := repositoryOfGoal(t, w.store, domain.GoalID(submitted.ID))

	t.Run("the document is checked as a document and reviewed with the document categories", func(t *testing.T) {
		verdicts := gateVerdicts(t, w, domain.TaskID(ids["contract"]))
		require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "artifact": "pass", "review": "pass"}, verdicts)
		receipts, err := w.store.Receipts(t.Context(), domain.TaskID(ids["contract"]))
		require.NoError(t, err)
		var categories []string
		for _, r := range receipts {
			if r.Gate().String() == "review" {
				for _, c := range r.Review().Results() {
					categories = append(categories, c.Category)
				}
			}
			if r.Gate().String() == "artifact" {
				require.Equal(t, "1 documents and 1 links checked", r.Evidence()[0].Summary)
			}
		}
		require.Equal(t, []string{"accuracy", "completeness", "scope", "conflicts"}, categories)
		require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass", "review": "pass"}, gateVerdicts(t, w, domain.TaskID(ids["limiter"])), "a code task has no artifact check")
	})

	t.Run("the writer was told it writes a document and the reviewer was told it reads one", func(t *testing.T) {
		writer, _ := w.runTexts(t, tl.started("contract")[0].RunID.String())
		require.True(t, hasText(writer, "you are an architect"))
		require.True(t, hasText(writer, "This task is a document"))
		builder, _ := w.runTexts(t, tl.started("limiter")[0].RunID.String())
		require.True(t, hasText(builder, "you are a builder"))
		require.False(t, hasText(builder, "This task is a document"))
		var reviewed int
		for _, r := range w.reviewerRuns(t) {
			texts, _ := w.runTexts(t, r.ID)
			if hasText(texts, "you are reading a document") {
				reviewed++
			}
		}
		require.Equal(t, 1, reviewed, "exactly one review run read a document")
	})

	t.Run("the code task starts after the document merged and its clone holds the document", func(t *testing.T) {
		require.Greater(t, tl.startedSeq("limiter", 1), tl.mergedSeq("contract"))
		require.Contains(t, shell(t, integration, "git", "ls-tree", "-r", "--name-only", tl.started("limiter")[0].Bases[0].Commit.String()), "docs/contract.md")
	})

	t.Run("the architect's page shows the task card", func(t *testing.T) {
		cards := 0
		for _, kind := range kinds(w.threadOf(t, "richard").Items) {
			if kind == "task" {
				cards++
			}
		}
		require.Equal(t, 1, cards, "the contract, and not the builder's task")
	})

	var shipped struct {
		Result struct {
			Goal struct {
				State string `json:"state"`
			} `json:"goal"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID)), &shipped))
	require.Equal(t, "shipped", shipped.Result.Goal.State)
	branch := "scv/goal-" + submitted.ID
	require.Equal(t, "# The limiter contract", firstLine(shell(t, w.origin, "git", "show", "refs/heads/"+branch+":docs/contract.md")), "the document is on the pushed branch")
	body, err := os.ReadFile(filepath.Join(ghDir, "pr-body.md"))
	require.NoError(t, err)
	require.Contains(t, string(body), "Task 1 of 2: `Write the limiter contract` (document)")
	require.Contains(t, string(body), "- artifact: pass")
	require.Contains(t, string(body), "Task 2 of 2: `Build the limiter`\n")
	goalValue, err := w.store.GetGoal(t.Context(), domain.GoalID(submitted.ID))
	require.NoError(t, err)
	var tasks []domain.Task
	receipts := map[domain.TaskID][]domain.Receipt{}
	for _, id := range goalValue.Tasks() {
		tk, err := w.store.GetTask(t.Context(), id)
		require.NoError(t, err)
		tasks = append(tasks, tk)
		receipts[id], err = w.store.Receipts(t.Context(), id)
		require.NoError(t, err)
	}
	require.Equal(t, land.BuildGoalBody(goalValue, tasks, receipts, land.NamesOf(t.Context(), w.store)), string(body))

	t.Run("the local goal branch goes once gh says its pull request was merged at the pushed tip, and the pushed branch stays", func(t *testing.T) {
		tip := shell(t, w.source, "git", "rev-parse", "refs/heads/"+branch)
		writeFile(t, ghDir, "gh.merged", "#!/bin/sh\n[ \"$1 $2 $3\" = \"pr view https://github.com/acme/demo/pull/7\" ] || exit 1\necho '{\"headRefOid\":\""+tip+"\",\"state\":\"MERGED\"}'\n")
		require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh.merged"), 0o755))
		require.NoError(t, os.Rename(filepath.Join(ghDir, "gh.merged"), filepath.Join(ghDir, "gh")))

		w.b.Work.TidyProject(t.Context(), goalValue.ProjectID())

		eventually.Until(t, func() bool {
			out, err := gittest.Command(context.Background(), "-C", w.source, "for-each-ref", "refs/heads/"+branch).Output()
			return err == nil && len(out) == 0
		}, 30*time.Second, 50*time.Millisecond, "the local goal branch was not deleted")
		require.Equal(t, tip, shell(t, w.origin, "git", "rev-parse", "refs/heads/"+branch))
	})
}

func roleOfPersona(t *testing.T, id string) domain.Role {
	t.Helper()
	for _, p := range domain.Cast() {
		if p.ID().String() == id {
			return p.Role()
		}
	}
	require.FailNow(t, "no such persona", id)
	return ""
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
