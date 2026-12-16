package e2e_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/knowledge"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const knowledgeTitle = "API tests need Postgres on port 5433"

func (f *floor) awaitRunText(t *testing.T, run, want string) []string {
	t.Helper()
	var texts []string
	eventually.Until(t, func() bool {
		texts, _ = f.runTexts(t, run)
		return hasText(texts, want)
	}, time.Minute, 20*time.Millisecond, "run %s says %q, it said %q", run, want, texts)
	return texts
}

func fakeInputs(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	require.NoError(t, err)
	var texts []string
	for line := range strings.Lines(string(raw)) {
		var in struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(line), &in) == nil {
			texts = append(texts, in.Text)
		}
	}
	return texts
}

func awaitInput(t *testing.T, path string, match func(string) bool, what string) string {
	t.Helper()
	var found string
	eventually.Until(t, func() bool {
		i := slices.IndexFunc(fakeInputs(t, path), match)
		if i >= 0 {
			found = fakeInputs(t, path)[i]
		}
		return i >= 0
	}, time.Minute, 20*time.Millisecond, "the CLI is sent %s", what)
	return found
}

func firstMessageOf(t *testing.T, path, run string) string {
	t.Helper()
	marker := "===== KNOWLEDGE " + run + " BEGIN ====="
	return awaitInput(t, path, func(text string) bool { return strings.Contains(text, marker) }, "the first message of run "+run)
}

func (f *floor) secondProjectTask(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	shell(t, repo, "git", "init", "--quiet", "--initial-branch=main")
	shell(t, repo, "git", "config", "user.name", "Owner")
	shell(t, repo, "git", "config", "user.email", "owner@example.com")
	writeFile(t, repo, "README.md", "billing\n")
	shell(t, repo, "git", "add", ".")
	shell(t, repo, "git", "commit", "--quiet", "-m", "base")
	project, err := f.b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Billing", Repository: repo, BaseBranch: "main"})
	require.NoError(t, err)
	created, err := f.b.Task.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: domain.ContractInput{
		Title: "Write the invoice", Objective: "invoice.txt exists", Criteria: []string{"invoice.txt exists"}, Scope: []string{"*.txt"},
	}})
	require.NoError(t, err)
	ready, err := f.b.Task.MakeReady(t.Context(), created.ID)
	require.NoError(t, err)
	started, err := f.b.Work.Start(t.Context(), work.StartInput{TaskID: ready.ID, PersonaID: "erlich"})
	require.NoError(t, err)
	return started.Run
}

func TestKnowledgeWalk_AnEntryOneTaskKeepsReachesTheNextTaskOfItsProjectOnlyAndAStaleChangeGetsTheCurrentText(t *testing.T) {
	t.Parallel()
	inputs := filepath.Join(t.TempDir(), "inputs.jsonl")
	f := newFloor(t, []floorTask{{key: "x"}, {key: "y", deps: []string{"x"}}}, "SCV_FAKE_INPUT_FILE="+inputs)
	projectID, err := domain.ParseProjectID(f.project)
	require.NoError(t, err)
	project, err := f.store.GetProject(t.Context(), projectID)
	require.NoError(t, err)
	root := project.Home().ID().String()
	f.b.Schedule.Kick()
	x := f.awaitLive(t, "x")

	require.NoError(t, f.b.Run.Send(t.Context(), x.Run, `fake:mcp knowledge_save {"level":"root","title":"`+knowledgeTitle+`","when":"Running the API tests","text":"Use the pg-test container."}`))
	f.awaitRunText(t, x.Run, "Kept for the root "+root+" of Demo: "+knowledgeTitle)
	listing, err := f.b.Knowledge.List(t.Context(), knowledge.ListInput{})
	require.NoError(t, err)
	require.Len(t, listing.Entries, 1)
	entry := listing.Entries[0]
	require.Equal(t, domain.KnowledgePlace{Level: domain.KnowledgeRoot, Project: projectID, Root: domain.RootID(root)}, entry.Place)
	require.Equal(t, domain.RecordAuthor(x.Persona), entry.Author)
	require.Equal(t, domain.RunID(x.Run), entry.Run)
	require.Equal(t, f.tasks["x"].String(), entry.Item)

	other := f.secondProjectTask(t)
	otherEcho := firstMessageOf(t, inputs, other)
	require.Contains(t, otherEcho, "No knowledge is kept for Billing yet.")
	require.NotContains(t, otherEcho, knowledgeTitle, "a task of another project is not given the entry")
	require.NoFileExists(t, filepath.Join(f.cfg.SkillRunsDir(), other, domain.KnowledgeCopiesFolder, "roots", root, entry.ID.Slug()+".md"))

	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")
	y := f.awaitLive(t, "y")
	folder := filepath.Join(f.cfg.SkillRunsDir(), y.Run, domain.KnowledgeCopiesFolder)
	echo := firstMessageOf(t, inputs, y.Run)
	require.Contains(t, echo, "===== KNOWLEDGE "+y.Run+" BEGIN =====")
	require.Contains(t, echo, "Knowledge the team kept for Demo: 1 entry (1 for the root "+root+").")
	require.Contains(t, echo, "## "+knowledgeTitle+"\nRoot "+root+". When: Running the API tests.")
	require.Contains(t, echo, "Use the pg-test container.")
	require.Contains(t, echo, "Every entry is also a file in "+folder+"; search them with Grep.")
	for _, said := range f.ownerTexts(t, y.Run) {
		require.NotContains(t, said, "===== KNOWLEDGE", "the section is context, not the owner's words")
	}
	copyPath := filepath.Join(folder, "roots", root, entry.ID.Slug()+".md")
	info, err := os.Stat(copyPath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o444), info.Mode().Perm(), "the copy is read only")

	_, err = f.b.Knowledge.Save(t.Context(), knowledge.Writer{Author: domain.RecordAuthorOwner}, knowledge.SaveInput{
		ID: entry.ID.String(), Level: "root", Project: f.project, Root: root, Title: knowledgeTitle, When: "Running the API tests", Text: "Use the pg-test container on port 5434 now.",
	})
	require.NoError(t, err)
	require.NoError(t, f.b.Run.Send(t.Context(), y.Run, `fake:mcp knowledge_save {"id":"`+entry.ID.String()+`","text":"Start the pg-test container first."}`))
	f.awaitRunText(t, y.Run, "The owner changed this entry at ")
	texts := f.awaitRunText(t, y.Run, "after your run started. This is the current text; save again with your change on top of it.")
	require.True(t, hasText(texts, "Use the pg-test container on port 5434 now."), "the refusal carries the current text")
	refreshed, err := os.ReadFile(copyPath)
	require.NoError(t, err)
	require.Contains(t, string(refreshed), "port 5434 now", "the run's copy is the current text again")

	require.NoError(t, f.b.Run.Send(t.Context(), y.Run, `fake:mcp knowledge_save {"id":"`+entry.ID.String()+`","text":"Use the pg-test container on port 5434 now. Start it first."}`))
	eventually.Until(t, func() bool {
		detail, err := f.b.Knowledge.Get(t.Context(), entry.ID.String())
		return err == nil && detail.Entry.Text == "Use the pg-test container on port 5434 now. Start it first."
	}, time.Minute, 20*time.Millisecond, "a save on top of the current text is kept")

	require.NoError(t, f.b.Run.Send(t.Context(), y.Run, `fake:mcp knowledge_retire {"id":"`+entry.ID.String()+`","reason":"The API tests use SQLite now"}`))
	f.awaitRunText(t, y.Run, "Retired "+knowledgeTitle)
	eventually.Until(t, func() bool {
		_, err := os.Stat(copyPath)
		return os.IsNotExist(err)
	}, time.Minute, 20*time.Millisecond, "a retired entry leaves the run's copies")
	detail, err := f.b.Knowledge.Get(t.Context(), entry.ID.String())
	require.NoError(t, err)
	require.True(t, detail.Entry.Retired)
	require.Equal(t, "The API tests use SQLite now", detail.Entry.RetiredReason)

	f.deliver(t, "y", "y.txt")
	f.awaitState(t, "y", "done")
	eventually.Until(t, func() bool {
		_, err := os.Stat(folder)
		return os.IsNotExist(err)
	}, time.Minute, 20*time.Millisecond, "the copies go when the run ends")
}
