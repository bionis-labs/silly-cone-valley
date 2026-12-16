package e2e_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func withTest(t *testing.T, w *taskWorld) *taskWorld {
	t.Helper()
	writeFile(t, w.source, "limit_test.go", "package demo\n\nfunc TestLimit() {}\n")
	shell(t, w.source, "git", "add", ".")
	shell(t, w.source, "git", "commit", "--quiet", "-m", "tests")
	return w
}

func (w *taskWorld) submitEdited(t *testing.T, edit func(worktree string)) task.TaskView {
	t.Helper()
	first := w.start(t)
	edit(w.worktree())
	w.commit(t, "result.txt")
	require.NoError(t, w.b.Run.Send(t.Context(), first.Run, submitMet))
	return first
}

func (w *taskWorld) guardNotes(t *testing.T) []string {
	t.Helper()
	receipts, err := w.b.Task.Receipts(t.Context(), w.task.ID)
	require.NoError(t, err)
	var notes []string
	for _, r := range receipts {
		if r.Gate != "guard" {
			continue
		}
		require.Equal(t, "pass", r.Verdict, "the guard notes what it saw and passes")
		for _, e := range r.Evidence {
			notes = append(notes, e.Notes...)
		}
	}
	return notes
}

func TestGuardNotesWalk_ATaskThatDeletesATestIsReviewedWithTheNotesAndNeitherFrozenNorSentBack(t *testing.T) {
	t.Parallel()
	w := withTest(t, newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=reviewapprove"))

	first := w.submitEdited(t, func(worktree string) {
		shell(t, worktree, "git", "rm", "--quiet", "limit_test.go")
	})
	verified := w.await(t, "verified")

	notes := []string{
		"This task deleted 1 protected file: \"limit_test.go\".",
		"This task touched 1 file outside its scope: \"limit_test.go\".",
	}
	require.Equal(t, notes, w.guardNotes(t))
	require.Empty(t, verified.Frozen)
	require.Equal(t, first.Attempts, verified.Attempts, "no attempt is spent")
	names := w.taskEventNames(t)
	require.Zero(t, countOf(names, "task.frozen"))
	require.Zero(t, countOf(names, "task.breaker_tripped"))
	require.Zero(t, countOf(names, "task.changes_requested"))
	texts, _ := w.runTexts(t, w.awaitReviewerEnded(t).ID)
	require.True(t, strings.HasPrefix(texts[0], "[scv-review]"))
	for _, note := range notes {
		require.Contains(t, texts[0], "- "+note+"\n", "the reviewer reads the guard's notes")
	}
}

func TestGuardNotesWalk_AMovedTestAndAFileOutsideTheScopeAreNotesForTheReview(t *testing.T) {
	t.Parallel()
	w := withTest(t, newTaskWorldOn(t, true, "SCV_FAKE_CLAUDE=reviewapprove"))

	w.submitEdited(t, func(worktree string) {
		shell(t, worktree, "git", "mv", "limit_test.go", "renamed_test.go")
		writeFile(t, worktree, "elsewhere/other.go", "package other\n")
	})
	w.await(t, "verified")

	require.Equal(t, []string{
		"This task deleted 1 protected file: \"limit_test.go\".",
		"This task touched 3 files outside its scope: \"elsewhere/other.go\", \"limit_test.go\", \"renamed_test.go\".",
	}, w.guardNotes(t))
	require.Zero(t, countOf(w.taskEventNames(t), "task.changes_requested"))
}
