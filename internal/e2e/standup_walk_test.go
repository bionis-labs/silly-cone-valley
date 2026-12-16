package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type standupReceipt struct {
	ID      string `json:"id"`
	Gate    string `json:"gate"`
	Verdict string `json:"verdict"`
	Commit  string `json:"commit"`
}

type standupTaskPage struct {
	Task struct {
		Commit string `json:"commit"`
	} `json:"task"`
	Receipts []standupReceipt `json:"receipts"`
}

type standupRecord struct {
	Record struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Title   string `json:"title"`
		Author  string `json:"author"`
		Item    string `json:"item"`
		Created string `json:"created"`
	} `json:"record"`
	Body      string `json:"body"`
	Backlinks []struct {
		ID string `json:"id"`
	} `json:"backlinks"`
	History []struct {
		Author  string `json:"author"`
		Subject string `json:"subject"`
	} `json:"history"`
}

func (a *api) writeStandup() string {
	a.t.Helper()
	var out struct {
		Result struct {
			RecordID string `json:"record_id"`
		} `json:"result"`
	}
	var status int
	var body []byte
	eventually.Until(a.t, func() bool {
		status, body = a.command("standup.write", `{}`)
		return status != http.StatusConflict || !strings.Contains(string(body), "standup_unavailable")
	}, patience, 100*time.Millisecond, "the vault is read")
	require.Equal(a.t, http.StatusOK, status, "standup.write: %s", body)
	require.NoError(a.t, json.Unmarshal(body, &out))
	return out.Result.RecordID
}

func (a *api) record(id string) standupRecord {
	a.t.Helper()
	var out standupRecord
	a.get("/api/v1/snapshot/record/"+id, &out)
	return out
}

func finalReceipts(page standupTaskPage) (passing, others []string) {
	latest := map[string]standupReceipt{}
	for _, r := range page.Receipts {
		if r.Commit == page.Task.Commit {
			latest[r.Gate] = r
		}
	}
	for _, r := range page.Receipts {
		if got := latest[r.Gate]; got.ID == r.ID && r.Verdict == "pass" {
			passing = append(passing, r.ID)
		} else {
			others = append(others, r.ID)
		}
	}
	return passing, others
}

func section(body, name string) string {
	_, rest, _ := strings.Cut(body, "## "+name+"\n")
	text, _, _ := strings.Cut(rest, "\n## ")
	return text
}

func TestStandupWalk_StandupNowListsTheShippedGoalWithItsReceiptsLinksTheDecisionAndIsCommittedByTheEngine(t *testing.T) {
	t.Parallel()
	w, a := newAPIWorld(t, "floordemo")
	shell(t, w.source, "git", "config", "remote.origin.url", "https://github.com/acme/demo.git")
	shell(t, w.source, "git", "config", "url."+w.origin+".pushInsteadOf", "https://github.com/acme/demo.git")
	submitted := a.submit(w)
	a.awaitGoal(submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	a.ok("goal.ship", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	decisions := w.decisions(t, a, 1).Records[0]

	awaitNextSecond()
	before := time.Now()
	id := a.writeStandup()
	after := time.Now()

	require.Regexp(t, regexp.MustCompile(`^standups/\d{4}-\d{2}-\d{2}$`), id)
	require.Contains(t, []string{"standups/" + before.Format(time.DateOnly), "standups/" + after.Format(time.DateOnly)}, id)
	first := a.record(id)
	require.Equal(t, "standup", first.Record.Type)
	require.Equal(t, "engine", first.Record.Author)
	shipped := section(first.Body, "Shipped")
	require.Contains(t, shipped, "Goal "+submitted.ID+": "+hostBrief)
	require.Contains(t, shipped, "Branch scv/goal-"+submitted.ID)
	require.Contains(t, shipped, "Compare https://github.com/acme/demo/compare/main...scv/goal-"+submitted.ID)

	var listed, unlisted []string
	for _, tk := range ready.Goal.Tasks {
		var page standupTaskPage
		a.get("/api/v1/snapshot/task/"+tk.TaskID, &page)
		passing, others := finalReceipts(page)
		require.NotEmpty(t, passing, tk.Key)
		require.Equal(t, 1, strings.Count(shipped, "Task "+tk.TaskID+": "), "%s is listed once, under its goal, and not again as a task of its own", tk.Key)
		listed, unlisted = append(listed, passing...), append(unlisted, others...)
	}
	for _, receipt := range listed {
		require.Contains(t, shipped, receipt, "a passing receipt of a shipped task is listed")
	}
	require.NotEmpty(t, unlisted, "the walk has receipts that are not the final passing ones (a first attempt, a failing review)")
	for _, receipt := range unlisted {
		require.NotContains(t, first.Body, receipt, "a receipt that is not a final pass is never listed")
	}
	require.Equal(t, "\nNothing.\n", section(first.Body, "At risk"))

	link := "[[" + decisions.ID + "|Plan approved: "
	require.Contains(t, section(first.Body, "Decided"), link)
	decision := a.record(decisions.ID)
	require.Contains(t, backlinkIDs(decision), id, "the decision's backlinks include the standup")

	commit := shell(t, w.cfg.VaultDir(), "git", "log", "--format=%an%n%ae%n%cn%n%s%n%(trailers:only,unfold)", "--", id+".md")
	require.Equal(t, 1, strings.Count(commit, "Silly-Cone-Valley-Persona:"))
	require.Regexp(t, regexp.MustCompile(`^engine\nengine@scv\.local\nengine\nstandup: Standup `+regexp.QuoteMeta(strings.TrimPrefix(id, "standups/"))+` \d\d:\d\d\n`), commit)
	require.Regexp(t, `^Standup `+regexp.QuoteMeta(strings.TrimPrefix(id, "standups/"))+` \d\d:\d\d$`, first.Record.Title, "the title carries the date and the minute")
	require.Contains(t, commit, "Silly-Cone-Valley-Persona: engine")
	require.Contains(t, commit, "Silly-Cone-Valley-Item: none")
	require.Contains(t, commit, "Silly-Cone-Valley-Run: none")
	require.Empty(t, shell(t, w.cfg.VaultDir(), "git", "status", "--porcelain"))
	require.FileExists(t, filepath.Join(w.cfg.VaultDir(), "standups", strings.TrimPrefix(id, "standups/")+".md"))

	secondID := a.writeStandup()
	require.Equal(t, id+"-2", secondID, "a second standup on the same day is -2 and the first is never replaced")
	second := a.record(secondID)
	require.Contains(t, second.Body, "Previous: [["+id+"]].")
	require.Equal(t, "\nNothing.\n", section(second.Body, "Shipped"), "the window starts at the first standup, so the goal is not listed twice")
	require.Equal(t, "\nNothing.\n", section(second.Body, "Decided"))
	require.Contains(t, backlinkIDs(a.record(id)), secondID, "the standups chain through Previous")
	require.Equal(t, 2, strings.Count(shell(t, w.cfg.VaultDir(), "git", "log", "--format=%an", "--", "standups"), "engine"))
}

func awaitNextSecond() {
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
}

func backlinkIDs(r standupRecord) []string {
	var ids []string
	for _, b := range r.Backlinks {
		ids = append(ids, b.ID)
	}
	slices.Sort(ids)
	return ids
}

func TestStandupWalk_AStandaloneTaskThatLandedIsShippedWithItsPassingReceiptsAndNotUnderAnyGoal(t *testing.T) {
	t.Parallel()
	d := newDesk1(t)
	e := d.engine(t)
	taskID := d.addTask(t, e)
	started := d.startAndCommit(t, e, taskID)
	e.ok("run.send", fmt.Sprintf(`{"run_id":%q,"text":%q}`, started.RunID, submitMet))
	e.awaitTask(taskID, "verified")
	e.ok("task.approve", fmt.Sprintf(`{"task_id":%q}`, taskID))
	e.awaitTask(taskID, "done")

	written := result[struct {
		RecordID string `json:"record_id"`
	}](t, e.ok("standup.write", `{}`))
	var rec standupRecord
	e.get("/api/v1/snapshot/record/"+written.RecordID, &rec)
	var page standupTaskPage
	e.get("/api/v1/snapshot/task/"+taskID, &page)

	shipped := section(rec.Body, "Shipped")
	require.Equal(t, 1, strings.Count(shipped, "Task "+taskID+": "))
	require.NotContains(t, shipped, "Goal ")
	passing, others := finalReceipts(page)
	require.NotEmpty(t, passing)
	for _, id := range passing {
		require.Contains(t, shipped, id)
	}
	for _, id := range others {
		require.NotContains(t, rec.Body, id)
	}
	require.Equal(t, "\nNothing.\n", section(rec.Body, "At risk"))
	require.NotContains(t, rec.Body, "$")
}
