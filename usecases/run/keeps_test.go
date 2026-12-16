package run_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const taskWorktree = "/repo/.scv/worktrees/t1"

func (r *rig) askRules(ctx context.Context, s *fakeSession, toolUseID, command string) <-chan answer {
	out := make(chan answer, 1)
	go func() {
		a, err := s.spec.Controller.Approve(s.requestContext(ctx), run.ToolRequest{SessionID: s.id, ToolUseID: toolUseID, Tool: "Bash", Input: bashInput(command), Rules: []string{"Bash(" + command + ")"}})
		out <- answer{a, err}
	}()
	return out
}

func (r *rig) builderRun(t *testing.T, persona, workspace string, earlier ...string) (string, *fakeSession) {
	t.Helper()
	r.addPersona(t, persona, domain.RoleBuilder)
	id := r.env.NewID()
	var runs []domain.RunID
	for _, e := range append(earlier, id) {
		runs = append(runs, domain.RunID(e))
	}
	view, err := r.svc.StartIn(t.Context(), run.StartInRequest{
		RunID: id, PersonaID: persona, Workspace: workspace, Prompt: "build it",
		Task: run.TaskRun{Regular: true, ForTask: true, InPlace: !domain.IsEngineWorktree(workspace), TaskRuns: runs},
	})
	require.NoError(t, err)
	session := r.rt.last()
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Bash"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	return view.ID, session
}

func TestKeep_ACardOfATaskRunOffersThisTaskAndAlwaysWithTheCLIsRules(t *testing.T) {
	r := newRig(t)
	id, session := r.builderRun(t, "dinesh", taskWorktree)

	r.askRules(t.Context(), session, "toolu_1", "touch a.txt")
	card := r.openCards(t, id, 1).Approvals[0]

	require.Equal(t, "runtime_ask", card.Reason)
	require.Equal(t, []string{"task", "always"}, card.Keeps)
	require.Equal(t, []string{"Bash(touch a.txt)"}, card.Rules)
}

func TestKeep_AnAllowForThisTaskAnswersTheCLIWithTheRuleAndEveryLaterRunOfTheTaskStartsWithIt(t *testing.T) {
	r := newRig(t)
	id, session := r.builderRun(t, "dinesh", taskWorktree)
	asked := r.askRules(t.Context(), session, "toolu_1", "touch a.txt")
	card := r.openCards(t, id, 1).Approvals[0]

	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow", Keep: "task"}))

	answer := settled(t, asked)
	require.True(t, answer.Allow)
	require.Equal(t, domain.KeepTask, answer.Keep)
	require.Equal(t, []string{"Bash(touch a.txt)"}, answer.Rules)
	r.builderRun(t, "gilfoyle", taskWorktree, id)
	require.Equal(t, []string{"Bash(touch a.txt)"}, r.rt.last().spec.Allowed)
	r.builderRun(t, "richard", "/repo/.scv/worktrees/t2")
	require.Empty(t, r.rt.last().spec.Allowed, "another task keeps nothing of it")
}

func TestKeep_AnAllowForThisTaskInAFolderSharedByTasksEndsWithThatTask(t *testing.T) {
	r := newRig(t)
	id, session := r.builderRun(t, "dinesh", "/home/me/notes")
	r.askRules(t.Context(), session, "toolu_1", "touch a.txt")
	card := r.openCards(t, id, 1).Approvals[0]
	require.Equal(t, []string{"task"}, card.Keeps, "a folder root offers no always")
	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow", Keep: "task"}))

	r.builderRun(t, "gilfoyle", "/home/me/notes", id)
	again := r.rt.last().spec.Allowed
	r.builderRun(t, "richard", "/home/me/notes")
	other := r.rt.last().spec.Allowed

	require.Equal(t, []string{"Bash(touch a.txt)"}, again)
	require.Empty(t, other, "another task in the same folder keeps nothing of it")
}

func TestKeep_AnAllowOnceAndAnAlwaysAreNotCarriedIntoTheTasksNextRun(t *testing.T) {
	r := newRig(t)
	id, session := r.builderRun(t, "dinesh", taskWorktree)
	once := r.askRules(t.Context(), session, "toolu_1", "touch a.txt")
	require.NoError(t, r.svc.Decide(t.Context(), r.openCards(t, id, 1).Approvals[0].ID, run.DecideInput{Decision: "allow"}))
	require.Empty(t, settled(t, once).Keep)
	always := r.askRules(t.Context(), session, "toolu_2", "touch b.txt")
	require.NoError(t, r.svc.Decide(t.Context(), r.openCards(t, id, 1).Approvals[0].ID, run.DecideInput{Decision: "allow", Keep: "always"}))
	require.Equal(t, domain.KeepAlways, settled(t, always).Keep)

	r.builderRun(t, "gilfoyle", taskWorktree, id)

	require.Empty(t, r.rt.last().spec.Allowed)
}

func TestKeep_AChatOffersNoKeepAndAKeepThatWasNotOfferedOrADenyThatKeepsIsRefused(t *testing.T) {
	r := newRig(t)
	c, session := r.regularChat(t)
	r.askRules(t.Context(), session, "toolu_1", "touch a.txt")
	chatCard := r.openCards(t, c.runID, 1).Approvals[0]
	id, taskSession := r.builderRun(t, "dinesh", taskWorktree)
	r.askRules(t.Context(), taskSession, "toolu_2", "touch b.txt")
	taskCard := r.openCards(t, id, 1).Approvals[0]

	require.Empty(t, chatCard.Keeps)
	require.ErrorIs(t, r.svc.Decide(t.Context(), chatCard.ID, run.DecideInput{Decision: "allow", Keep: "task"}), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.Decide(t.Context(), taskCard.ID, run.DecideInput{Decision: "deny", Keep: "task"}), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.Decide(t.Context(), taskCard.ID, run.DecideInput{Decision: "allow", Keep: "forever"}), domain.ErrInvalid)
	require.Len(t, r.openCards(t, id, 1).Approvals, 1, "a refused keep leaves the card open")
}
