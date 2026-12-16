package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

func answerOf(t *testing.T, b *bridges.Bridges, persona, asked string) string {
	t.Helper()
	var answer string
	eventually.Until(t, func() bool {
		view, err := b.Thread.Thread(t.Context(), persona)
		require.NoError(t, err)
		for i, item := range view.Items {
			if item.Kind == thread.ItemQueued {
				return false
			}
			if item.Kind == thread.ItemOwner && strings.Contains(item.Text, asked) {
				for _, later := range view.Items[i+1:] {
					if later.Kind == thread.ItemPersona {
						answer = later.Text
						return true
					}
				}
			}
		}
		return false
	}, 6*time.Minute, time.Second, "%s never answered %q", persona, asked)
	return answer
}

func TestRealClaude_TheWholeThreadATalkAGoalAQueuedMessageABuilderAskedAboutItsLastTaskAndTheReviewer(t *testing.T) {
	requireRealCLI(t, "to run against the real claude CLI and your login; it runs a real goal, so it uses a real amount of your window")
	models := config.Models{Host: modelFromEnv(floorModelHostEnv, "opus"), Builder: modelFromEnv(floorModelBuilderEnv, "sonnet"), Reviewer: modelFromEnv(floorModelReviewerEnv, "opus")}
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	ghDir := filepath.Join(base, "bin")
	writeFile(t, ghDir, "gh", "#!/bin/sh\nexit 1\n")
	require.NoError(t, os.Chmod(filepath.Join(ghDir, "gh"), 0o755))
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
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

	root := filepath.Join(base, "scv-e2e-real-whole-thread")
	t.Cleanup(func() { removeCliFolders(t, realHome, base) })
	env := []string{"HOME=" + realHome, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	cfg := realConfig(root, realHome, env)
	cfg.Models = models
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	answerApprovals(t, b)
	project, err := b.Task.AddProject(t.Context(), task.AddProjectInput{Name: "Tiny", Repository: source, BaseBranch: "main"})
	require.NoError(t, err)
	viewOf := func(persona string) thread.View {
		view, err := b.Thread.Thread(t.Context(), persona)
		require.NoError(t, err)
		return view
	}

	talk, err := b.Thread.Send(t.Context(), "erlich", "Remember the code word plum. Reply with the single word noted.")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		detail, err := b.Run.Detail(t.Context(), talk.RunID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns >= 1 && !detail.Run.TurnRunning
	}, 4*time.Minute, time.Second, "Erlich did not answer; is claude logged in?")

	submitted, err := b.Goal.Submit(t.Context(), project.ID, realGoalBrief)
	require.NoError(t, err)
	eventually.Until(t, func() bool { v := viewOf("erlich"); return v.Live && !v.Chat }, 2*time.Minute, 100*time.Millisecond, "the host never started planning")
	asked, err := b.Thread.Send(t.Context(), "erlich", "While you plan: what was the code word I gave you at the start? Answer with that word only.")
	require.NoError(t, err)
	require.True(t, asked.Queued)

	var planned goal.GoalView
	eventually.Until(t, func() bool {
		planned, err = b.Goal.Get(t.Context(), submitted.ID)
		return err == nil && (planned.State == "proposed" || planned.Problem != "")
	}, 12*time.Minute, time.Second, "the host never finished planning")
	require.Equal(t, "proposed", planned.State, planned.Problem)
	require.Contains(t, strings.ToLower(answerOf(t, b, "erlich", "While you plan")), "plum")

	_, err = b.Goal.Approve(t.Context(), submitted.ID)
	require.NoError(t, err)
	var done goal.GoalView
	eventually.Until(t, func() bool {
		done, err = b.Goal.Get(t.Context(), submitted.ID)
		require.NoError(t, err)
		return done.State == "ready_to_ship"
	}, 20*time.Minute, 2*time.Second, "the goal did not reach ready_to_ship")
	require.NotEmpty(t, done.Tasks)

	builder := done.Tasks[0].Persona
	require.NotEmpty(t, builder)
	cards := 0
	for _, item := range viewOf(builder).Items {
		if item.Kind == thread.ItemTask {
			cards++
		}
	}
	require.Positive(t, cards, "the builder's conversation has a card for its task")
	reply := strings.ToLower(answerOfAfter(t, b, builder, "Which files did you change in your last task?"))
	t.Logf("%s answered: %s", builder, reply)
	require.True(t, strings.Contains(reply, "tiny") || strings.Contains(reply, "readme"), "the builder could not say which files it changed: %q", reply)

	builderTask, err := b.Task.Get(t.Context(), done.Tasks[0].Task)
	require.NoError(t, err)
	require.NotEmpty(t, builderTask.Commit)
	commitReply := strings.ToLower(answerOfAfter(t, b, builder, "Use your memory_recall tool to look up which commit you submitted for your last task, then tell me the commit hash."))
	t.Logf("%s on its commit: %s", builder, commitReply)
	require.Contains(t, commitReply, builderTask.Commit[:7], "the builder did not recall its commit from its work log")

	patchReply := strings.ToLower(answerOfAfter(t, b, builder, "Use your commit_read tool on that commit, then list the file names the commit changes."))
	t.Logf("%s on the patch of its commit: %s", builder, patchReply)
	require.True(t, strings.Contains(patchReply, "tiny") || strings.Contains(patchReply, "readme"), "the builder could not read its own commit: %q", patchReply)
	require.Positive(t, toolCalls(t, b, builder, "commit_read"), "the builder never called commit_read")

	suggestedBefore := len(viewOf("erlich").Suggestions)
	t.Logf("erlich after suggesting: %s", answerOfAfter(t, b, "erlich", "Use your goal_suggest tool to suggest to me a goal: add a Divide function to the tiny package with a test. Then say suggested."))
	require.Len(t, viewOf("erlich").Suggestions, suggestedBefore+1, "the host never suggested the goal")
	require.NotEmpty(t, viewOf("erlich").Suggestions[suggestedBefore].Brief)

	peek := answerOfAfter(t, b, "erlich", "Use your memory_recall tool with persona gilfoyle to read his latest review, then tell me in one sentence what he concluded.")
	t.Logf("erlich on gilfoyle's review: %s", peek)
	require.Greater(t, len(peek), 30)
	_, err = b.Thread.Send(t.Context(), "erlich", "Save a note titled Owner style with the text: the owner wants small tasks. Use your memory_save tool, then say saved.")
	require.NoError(t, err)
	eventually.Until(t, func() bool {
		notes, err := b.Memory.Notes(t.Context(), "erlich")
		require.NoError(t, err)
		return len(notes) == 1 && strings.Contains(strings.ToLower(notes[0].Text), "small")
	}, 4*time.Minute, time.Second, "the host did not save the note")
	requireNoteCommit(t, b, cfg.VaultDir())

	page, err := everyRun(t, b.Run)
	require.NoError(t, err)
	delegated := 0
	for _, r := range page.Runs {
		if r.PersonaID != "gilfoyle" {
			continue
		}
		detail, err := b.Run.Detail(t.Context(), r.ID, 0, 1000)
		require.NoError(t, err)
		for _, e := range detail.Events {
			if tool, ok := e.Event.(domain.ToolRequested); ok && tool.Tool == domain.ToolAgent {
				delegated++
			}
		}
	}
	t.Logf("the reviewer handed a pass to the fresh subagent %d times", delegated)
	require.Positive(t, viewOf("gilfoyle").Context, "the reviewer's conversation size was recorded")
}

func answerOfAfter(t *testing.T, b *bridges.Bridges, persona, question string) string {
	t.Helper()
	_, err := b.Thread.Send(t.Context(), persona, question)
	require.NoError(t, err)
	return answerOf(t, b, persona, question)
}

func toolCalls(t *testing.T, b *bridges.Bridges, persona, tool string) int {
	t.Helper()
	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	calls := 0
	for _, r := range desk.Runs {
		if r.PersonaID != persona {
			continue
		}
		detail, err := b.Run.Detail(t.Context(), r.ID, 0, 2000)
		require.NoError(t, err)
		for _, e := range detail.Events {
			if requested, ok := e.Event.(domain.ToolRequested); ok && strings.HasSuffix(requested.Tool, tool) {
				calls++
			}
		}
	}
	return calls
}

func requireNoteCommit(t *testing.T, b *bridges.Bridges, vaultDir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(vaultDir, "personas", "erlich", "notes", "*-owner-style*.md"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	_, headerRun, found := strings.Cut(string(raw), "\nrun: \"")
	require.True(t, found, "the note's header names a run")
	run, _, _ := strings.Cut(headerRun, "\"")
	require.NotEqual(t, domain.RecordUnset, run)
	var commit string
	eventually.Until(t, func() bool {
		commit = shell(t, vaultDir, "git", "log", "--format=%an%n%s%n%(trailers:only,unfold)", "--", filepath.Join("personas", "erlich", "notes", filepath.Base(files[0])))
		return commit != ""
	}, 30*time.Second, 200*time.Millisecond, "the note was never committed")
	t.Logf("the note's commit:\n%s", commit)
	require.Contains(t, commit, "erlich\nnote: Owner style\n")
	require.Contains(t, commit, "Silly-Cone-Valley-Persona: erlich")
	require.Contains(t, commit, "Silly-Cone-Valley-Run: "+run)
	desk, err := everyRun(t, b.Run)
	require.NoError(t, err)
	chatRun := false
	for _, r := range desk.Runs {
		chatRun = chatRun || r.ID == run && r.PersonaID == "erlich"
	}
	require.True(t, chatRun, "the run in the trailer is one of Erlich's runs")
}
