package e2e_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const recordingOpen = "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$(dirname \"$0\")/opened.log\"\n"

func stubBrowser(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"open", "xdg-open"} {
		writeFile(t, dir, name, recordingOpen)
		require.NoError(t, os.Chmod(filepath.Join(dir, name), 0o755))
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return filepath.Join(dir, "opened.log")
}

func openedAddresses(t *testing.T, log string) []string {
	t.Helper()
	raw, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	return strings.Fields(string(raw))
}

type sourceRow struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Opened bool   `json:"opened"`
	Record string `json:"record"`
}

type pageWithSources struct {
	Record struct {
		ID        string `json:"id"`
		Readable  bool   `json:"readable"`
		Untrusted bool   `json:"untrusted"`
	} `json:"record"`
	Body    string      `json:"body"`
	Links   []any       `json:"links"`
	Sources []sourceRow `json:"sources"`
}

type publishedGoalPage struct {
	Goal struct {
		State     string `json:"state"`
		Published bool   `json:"published"`
		Landings  []any  `json:"landings"`
		Tasks     []struct {
			Key    string `json:"key"`
			Kind   string `json:"kind"`
			State  string `json:"state"`
			Record string `json:"record"`
		} `json:"tasks"`
	} `json:"goal"`
}

func (rw *researchWorld) sourcesOf(t *testing.T, id string) pageWithSources {
	t.Helper()
	var page pageWithSources
	rw.a.get("/api/v1/snapshot/record/"+id, &page)
	return page
}

func (rw *researchWorld) commitVaultFile(t *testing.T, name, text string) {
	t.Helper()
	vault := rw.cfg.VaultDir()
	writeFile(t, vault, name, text)
	shell(t, vault, "git", "add", "--", name)
	shell(t, vault, "git", "-c", "user.name=Owner", "-c", "user.email=owner@example.org", "commit", "--quiet", "-m", "owner: "+name)
}

func TestPagesWalk_APublishedResearchGoalShowsItsRecordsWithSourcesAndOpenedFlagsAndOpensOnlyAnHTTPSAddressTheRecordHolds(t *testing.T) {
	opened := stubBrowser(t)
	iw := newInputsWorld(t)
	a := iw.a
	goal := iw.submitBrief(t, inputsResearchBrief)
	a.awaitGoal(goal.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, goal.ID))
	a.awaitGoal(goal.ID, "shipped")
	ids := iw.goalTasks(t, goal.ID)
	surveyRecord, _ := iw.surveyRecordBody(t, ids["survey"])
	var compareRecord string
	for _, tk := range iw.board(t).Tasks {
		if tk.ID == ids["compare"] {
			compareRecord = tk.Record
		}
	}
	require.NotEmpty(t, compareRecord)

	t.Run("the goal says it was published, has no pull request and carries the record of each research task", func(t *testing.T) {
		var page publishedGoalPage
		a.get("/api/v1/snapshot/goal/"+goal.ID, &page)
		require.Equal(t, "shipped", page.Goal.State)
		require.True(t, page.Goal.Published)
		require.Empty(t, page.Goal.Landings)
		records := map[string]string{}
		for _, tk := range page.Goal.Tasks {
			require.Equal(t, "research", tk.Kind)
			require.Equal(t, "done", tk.State)
			records[tk.Key] = tk.Record
		}
		require.Equal(t, map[string]string{"survey": surveyRecord, "compare": compareRecord}, records)
	})

	t.Run("a thread card of a done research task says what kind of task it is, on the wire", func(t *testing.T) {
		var thread struct {
			Items []struct {
				Task *struct {
					State string `json:"state"`
					Kind  string `json:"kind"`
				} `json:"task"`
			} `json:"items"`
		}
		a.get("/api/v1/snapshot/thread/laurie", &thread)
		var found int
		for _, item := range thread.Items {
			if item.Task != nil && item.Task.State == "done" {
				found++
				require.Equal(t, "research", item.Task.Kind)
			}
		}
		require.Equal(t, 2, found, "Laurie has a card for each of her two done tasks")
	})

	survey := iw.sourcesOf(t, surveyRecord)
	compare := iw.sourcesOf(t, compareRecord)

	t.Run("the survey record is untrusted, has no link and lists each web source as not opened, because nothing could be", func(t *testing.T) {
		require.True(t, survey.Record.Untrusted)
		require.True(t, survey.Record.Readable)
		require.Empty(t, survey.Links, "no wiki link of a research record resolves to anything")
		require.NotEmpty(t, survey.Sources)
		doc, err := domain.ParseResearchMarkdown(survey.Body)
		require.NoError(t, err)
		require.Len(t, survey.Sources, len(doc.Report().Sources()))
		for i, row := range survey.Sources {
			want := doc.Report().Sources()[i]
			require.Equal(t, want.ID().String(), row.ID)
			require.Equal(t, want.Title(), row.Title)
			require.True(t, strings.HasPrefix(row.URL, "https://"), row.URL)
			require.False(t, row.Opened, "no run could open a page before the web exists")
		}
	})

	t.Run("the comparison cites the survey as a record, which counts as opened and is not a web address", func(t *testing.T) {
		require.True(t, compare.Record.Untrusted)
		require.Equal(t, []sourceRow{{ID: "s1", URL: "record:" + surveyRecord, Title: "The earlier survey", Opened: true, Record: surveyRecord}}, compare.Sources)
		require.Contains(t, compare.Body, "wrote this from memory and from earlier research records, and no web page was opened")
	})

	t.Run("opening a web source hands exactly its address to the browser, and nothing else ever does", func(t *testing.T) {
		a.refused("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":%q,"expect_host":"example.org.evil.example"}`, surveyRecord, survey.Sources[0].ID), http.StatusNotFound, "not_found")
		a.ok("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":%q,"expect_host":%q}`, surveyRecord, survey.Sources[0].ID, strings.Split(strings.TrimPrefix(survey.Sources[0].URL, "https://"), "/")[0]))
		eventually.Until(t, func() bool { return len(openedAddresses(t, opened)) == 1 }, 10*time.Second, 20*time.Millisecond, "the browser command was never run")
		require.Equal(t, []string{survey.Sources[0].URL}, openedAddresses(t, opened), "the real opener ran the system command with the address and nothing else, after the request had ended")
	})

	t.Run("a record source, a source the record does not hold and an id that is no record id are refused", func(t *testing.T) {
		a.refused("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":"s1"}`, compareRecord), http.StatusNotFound, "not_found")
		a.refused("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":"s99"}`, surveyRecord), http.StatusNotFound, "not_found")
		a.refused("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":"%s"}`, surveyRecord, survey.Sources[0].URL), http.StatusNotFound, "not_found")
		a.refused("record.open_source", `{"record_id":"../../etc/passwd","source_id":"s1"}`, http.StatusBadRequest, "invalid")
		a.refused("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":"s1","url":"https://evil.example/"}`, surveyRecord), http.StatusBadRequest, "invalid")
		require.Len(t, openedAddresses(t, opened), 1)
	})

	t.Run("a hostile file in the vault shows no source, stays untrusted where it is a research file and opens nothing", func(t *testing.T) {
		file := iw.recordFile(t, surveyRecord)
		renamed := func(id, text string) string {
			return strings.Replace(text, `id: "`+surveyRecord+`"`, `id: "`+id+`"`, 1)
		}
		hostile := renamed("research/2026-11-28-hostile", strings.Replace(file, "https://", "file:///", 1))
		typo := renamed("research/2026-11-28-typo", strings.Replace(file, `untrusted: "true"`, `untrusted: "yes"`, 1))
		lookalike := renamed("decisions/2026-11-28-lookalike", strings.Replace(file, `type: "research"`, `type: "decision"`, 1))
		for _, variant := range []string{hostile, typo, lookalike} {
			require.NotEqual(t, file, variant)
		}
		iw.commitVaultFile(t, "research/2026-11-28-hostile.md", hostile)
		iw.commitVaultFile(t, "research/2026-11-28-typo.md", typo)
		iw.commitVaultFile(t, "decisions/2026-11-28-lookalike.md", lookalike)
		for _, id := range []string{"research/2026-11-28-hostile", "research/2026-11-28-typo", "decisions/2026-11-28-lookalike"} {
			eventually.Until(t, func() bool {
				status, _ := a.do(http.MethodGet, "/api/v1/snapshot/record/"+id, "", false)
				return status == http.StatusOK
			}, time.Minute, 100*time.Millisecond, "the vault has not picked up %s", id)
			page := iw.sourcesOf(t, id)
			require.Empty(t, page.Sources, id)
			a.refused("record.open_source", fmt.Sprintf(`{"record_id":%q,"source_id":"s1"}`, id), http.StatusNotFound, "not_found")
		}
		typoPage := iw.sourcesOf(t, "research/2026-11-28-typo")
		require.False(t, typoPage.Record.Readable)
		require.True(t, typoPage.Record.Untrusted, "an unreadable research file fails closed")
		require.Len(t, openedAddresses(t, opened), 1, "none of them reached the browser")
	})
}

func (rw *researchWorld) recordFile(t *testing.T, id string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(rw.cfg.VaultDir(), id+".md"))
	require.NoError(t, err)
	return string(raw)
}
