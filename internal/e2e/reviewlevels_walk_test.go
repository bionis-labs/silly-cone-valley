package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type reviewShape struct {
	Level  string `json:"level"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

type reviewedTaskPage struct {
	Task struct {
		State  string      `json:"state"`
		Review reviewShape `json:"review"`
	} `json:"task"`
	Receipts []struct {
		Gate    string `json:"gate"`
		Verdict string `json:"verdict"`
	} `json:"receipts"`
	Events []struct {
		Type string `json:"type"`
		Data struct {
			From   string `json:"from"`
			To     string `json:"to"`
			By     string `json:"by"`
			Reason string `json:"reason"`
			Review any    `json:"review"`
		} `json:"data"`
	} `json:"events"`
}

func (p reviewedTaskPage) gates() map[string]string {
	out := map[string]string{}
	for _, r := range p.Receipts {
		out[r.Gate] = r.Verdict
	}
	return out
}

func (p reviewedTaskPage) raises() []reviewShape {
	var out []reviewShape
	for _, e := range p.Events {
		if e.Type == "task.review_set" {
			out = append(out, reviewShape{Level: e.Data.From + ">" + e.Data.To, By: e.Data.By, Reason: e.Data.Reason})
		}
	}
	return out
}

func (p reviewedTaskPage) verifiedWith() any {
	for _, e := range p.Events {
		if e.Type == "task.verified" {
			return e.Data.Review
		}
	}
	return nil
}

func (w *taskWorld) reviewTextsFor(t *testing.T, file string) [][]string {
	t.Helper()
	var out [][]string
	for _, r := range w.reviewerRuns(t) {
		texts, _ := w.runTexts(t, r.ID)
		if hasText(texts, "Commit "+file+" to the repository.") {
			out = append(out, texts)
		}
	}
	return out
}

func TestReviewLevelsWalk_EachTaskIsReviewedAsItsLevelSaysAndTheBuilderTheEngineAndTheOwnerRaiseOrSetIt(t *testing.T) {
	t.Parallel()
	ghDir := t.TempDir()
	writeFile(t, ghDir, "gh", recordingGH)
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	w := withTest(t, newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=levels", "PATH="+ghDir+string(os.PathListSeparator)+os.Getenv("PATH")))
	a := serveAPI(t, w)
	a.ok("persona.dismiss", `{"persona_id":"danny"}`)
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")

	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	var plan struct {
		Goal struct {
			Plan struct {
				Items []struct {
					Key    string      `json:"key"`
					Review reviewShape `json:"review"`
				} `json:"items"`
			} `json:"plan"`
		} `json:"goal"`
	}
	a.get("/api/v1/snapshot/goal/"+submitted.ID, &plan)
	planned := map[string]reviewShape{}
	for _, item := range plan.Goal.Plan.Items {
		planned[item.Key] = item.Review
	}
	require.Equal(t, reviewShape{Level: "none", By: "host", Reason: "A one-line note; the checks are enough."}, planned["notes"], "the plan card carries the host's level and reason")
	require.Equal(t, "light", planned["risky"].Level)

	a.refused("goal.approve", fmt.Sprintf(`{"goal_id":%q,"reviews":{"nope":"light"}}`, submitted.ID), http.StatusBadRequest, "invalid")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q,"reviews":{"quick":"light"}}`, submitted.ID))
	ids := map[string]string{}
	for _, tk := range a.goalPage(submitted.ID).Goal.Tasks {
		ids[tk.Key] = tk.TaskID
	}
	require.Len(t, ids, 6)
	a.ok("task.set_review", fmt.Sprintf(`{"task_id":%q,"level":"none","reason":"I read the wiring myself."}`, ids["wiring"]))

	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	require.Equal(t, 6, ready.Goal.Merged)
	pages := map[string]reviewedTaskPage{}
	for key, id := range ids {
		var page reviewedTaskPage
		a.get("/api/v1/snapshot/task/"+id+"?limit=1000", &page)
		pages[key] = page
	}

	t.Run("a none task is verified on the engine's checks alone and says so", func(t *testing.T) {
		notes := pages["notes"]
		require.Equal(t, map[string]string{"guard": "pass", "checklist": "pass"}, notes.gates())
		require.Equal(t, reviewShape{Level: "none", By: "host", Reason: "A one-line note; the checks are enough."}, notes.Task.Review)
		require.Equal(t, "none", notes.verifiedWith(), "task.verified records that no reviewer read it")
		require.Empty(t, w.reviewTextsFor(t, "notes.txt"), "no reviewer ran")
	})

	t.Run("the engine raises a none task that empties a test to full and it is reviewed", func(t *testing.T) {
		tidy := pages["tidy"]
		require.Equal(t, "pass", tidy.gates()["review"])
		raises := tidy.raises()
		require.Len(t, raises, 1)
		require.Equal(t, "none>full", raises[0].Level)
		require.Equal(t, "engine", raises[0].By)
		require.Contains(t, raises[0].Reason, "This task removed 2 of 3 lines in protected files")
		require.Equal(t, "full", tidy.verifiedWith())
		reviews := w.reviewTextsFor(t, "tidy.txt")
		require.Len(t, reviews, 1)
		require.False(t, hasText(reviews[0], "This is a light review"))
	})

	t.Run("the owner's level at approval makes a light review", func(t *testing.T) {
		quick := pages["quick"]
		require.Equal(t, reviewShape{Level: "light", By: "owner"}, quick.Task.Review)
		require.Equal(t, "pass", quick.gates()["review"])
		reviews := w.reviewTextsFor(t, "quick.txt")
		require.Len(t, reviews, 1)
		require.True(t, hasText(reviews[0], "This is a light review"))
	})

	t.Run("a builder raises its light task to full at hand-in", func(t *testing.T) {
		risky := pages["risky"]
		require.Equal(t, []reviewShape{{Level: "light>full", By: "builder", Reason: "The change touches the limiter's error path."}}, risky.raises())
		require.Equal(t, "full", risky.verifiedWith())
		reviews := w.reviewTextsFor(t, "risky.txt")
		require.Len(t, reviews, 1)
		require.False(t, hasText(reviews[0], "This is a light review"))
	})

	t.Run("the host's full task is reviewed in full", func(t *testing.T) {
		require.Equal(t, "full", pages["core"].verifiedWith())
		require.Equal(t, "pass", pages["core"].gates()["review"])
		require.Len(t, w.reviewTextsFor(t, "core.txt"), 1)
	})

	t.Run("the owner sets a task to none before it is verified", func(t *testing.T) {
		wiring := pages["wiring"]
		require.Equal(t, []reviewShape{{Level: "full>none", By: "owner", Reason: "I read the wiring myself."}}, wiring.raises())
		require.Equal(t, "none", wiring.verifiedWith())
		require.NotContains(t, wiring.gates(), "review")
		a.refused("task.set_review", fmt.Sprintf(`{"task_id":%q,"level":"full"}`, ids["wiring"]), http.StatusConflict, "conflict")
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
	raw, err := os.ReadFile(filepath.Join(ghDir, "pr-body.md"))
	require.NoError(t, err)
	body := string(raw)
	for _, line := range []string{
		"Review: none (the host's choice: `A one-line note; the checks are enough.`).",
		"Review: full, by Gilfoyle (the engine raised it: `This task removed 2 of 3 lines in protected files",
		"Review: light, by Gilfoyle.",
		"Review: full, by Gilfoyle (the builder asked for it: `The change touches the limiter's error path.`).",
		"Review: full, by Gilfoyle (the host's choice: `The core carries the goal.`).",
		"Review: none (the owner's choice: `I read the wiring myself.`).",
	} {
		require.True(t, strings.Contains(body, line), "the pull request says %q:\n%s", line, body)
	}
	require.Equal(t, 6, strings.Count(body, "\nReview: "))
}
