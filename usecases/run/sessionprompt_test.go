package run_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var projectGuidance = []domain.GuidanceFile{{Name: "CLAUDE.md", Text: "Run the gate before you say done."}}

func (r *rig) setOwnSetup(t *testing.T, id domain.PersonaID, on bool) domain.Persona {
	t.Helper()
	p, err := r.store.UpdatePersona(t.Context(), id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetOwnSetup(on, r.env.Now())
	})
	require.NoError(t, err)
	return p
}

func regularTaskRequest() run.StartInRequest {
	req := startRequest()
	req.Task.Regular = true
	return req
}

func TestStartIn_ARegularRunWithoutTheOwnersSetupGetsWhoItIsItsVoiceAndTheProjectsCLAUDEmdAsItsAppendedPrompt(t *testing.T) {
	r := newRig(t)
	r.ws.guidance = projectGuidance
	erlich, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)

	view, err := r.svc.StartIn(t.Context(), regularTaskRequest())

	require.NoError(t, err)
	spec := r.rt.last().spec
	require.True(t, spec.Regular)
	require.False(t, spec.OwnSetup)
	require.Equal(t, domain.SessionPrompt(erlich, domain.RunID(view.ID), projectGuidance, nil)+"\n\n"+domain.SessionToolsGuidance(nil), spec.Prompt)
	require.Contains(t, spec.Prompt, "===== CLAUDE.md "+view.ID+" BEGIN =====", "the markers carry this run's id")
	voice, _ := domain.VoiceOf("erlich")
	require.Contains(t, spec.Prompt, voice)
	require.Contains(t, spec.Prompt, "Run the gate before you say done.")
	require.Equal(t, []string{"/data/ws/task-1"}, r.ws.guidanceAsked(), "the CLAUDE.md is read at the root of the folder the run works in")
	require.Equal(t, []string{"do the task"}, r.rt.last().sentTexts(), "the owner's message stays as it was")
}

func TestStartIn_ARegularRunIssuedTheAskToolsIsToldToAskThroughThemAndWhichOfClaudeCodesToolsAreOffAfterWhoItIs(t *testing.T) {
	r := newRig(t)
	erlich, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)
	req := regularTaskRequest()
	req.Task.Gateway = []string{"mcp__scv__work_submit", "mcp__scv__owner_ask", "mcp__scv__owner_ask_withdraw"}

	view, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, domain.SessionPrompt(erlich, domain.RunID(view.ID), nil, nil)+"\n\n"+domain.SessionToolsGuidance(req.Task.Gateway), r.rt.last().spec.Prompt)
	require.Contains(t, r.rt.last().spec.Prompt, domain.AskGuidance(req.Task.Gateway)+" Claude Code's AskUserQuestion, EnterPlanMode")
}

func TestStartIn_ARegularRunWithTheOwnersSetupGetsOnlyItsNameRoleAndBriefAndTheCLIReadsTheCLAUDEmdItself(t *testing.T) {
	r := newRig(t)
	r.ws.guidance = projectGuidance
	erlich := r.setOwnSetup(t, "erlich", true)

	view, err := r.svc.StartIn(t.Context(), regularTaskRequest())

	require.NoError(t, err)
	spec := r.rt.last().spec
	require.True(t, spec.OwnSetup)
	require.Equal(t, domain.SessionPrompt(erlich, domain.RunID(view.ID), nil, nil)+"\n\n"+domain.SessionToolsGuidance(nil), spec.Prompt, "the tools are off in the owner's own setup too")
	require.NotContains(t, spec.Prompt, "Run the gate")
	require.Empty(t, r.ws.guidanceAsked())
}

func TestStart_AConfinedRunGetsNoAppendedPromptAndReadsNoCLAUDEmd(t *testing.T) {
	r := newRig(t)
	r.ws.guidance = projectGuidance

	_, session := r.confined(t, "erlich", "plan it")

	require.False(t, session.spec.Regular)
	require.Empty(t, session.spec.Prompt)
	require.Empty(t, r.ws.guidanceAsked())
}

func TestStartIn_ACLAUDEmdThatCannotBeReadNeverStopsARunItStartsWithoutIt(t *testing.T) {
	r := newRig(t)
	r.ws.guidanceErr = errors.New("permission denied")
	erlich, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)

	view, err := r.svc.StartIn(t.Context(), regularTaskRequest())

	require.NoError(t, err)
	require.Equal(t, domain.SessionPrompt(erlich, domain.RunID(view.ID), nil, nil)+"\n\n"+domain.SessionToolsGuidance(nil), r.rt.last().spec.Prompt)
}

func TestStartIn_ARunOverSeveralRootsReadsEachRootsCLAUDEmdAndOnlyATaskRunIsToldToCommitInThem(t *testing.T) {
	roots := []domain.RootPlace{{Root: "repo", Folder: "/data/ws/task-1"}, {Root: "web", Folder: "/home/me/web/.scv/worktrees/t"}}
	launch := func(forTask bool) (run.SessionSpec, []string) {
		r := newRig(t)
		r.ws.guidance = projectGuidance
		req := regularTaskRequest()
		req.Task = req.Task.InRoots(roots)
		req.Task.ForTask = forTask
		_, err := r.svc.StartIn(t.Context(), req)
		require.NoError(t, err)
		return r.rt.last().spec, r.ws.guidanceAsked()
	}

	reviewer, asked := launch(false)
	builder, _ := launch(true)

	require.Contains(t, asked, "/home/me/web/.scv/worktrees/t", "the reviewer reads the other root's CLAUDE.md")
	require.Contains(t, reviewer.AddDirs, "/home/me/web/.scv/worktrees/t")
	require.NotContains(t, reviewer.Prompt, "Commit your work in each root")
	require.Contains(t, builder.Prompt, "Commit your work in each root")
}

func TestResume_AResumedRegularRunIsLaunchedWithItsAppendedPromptAgain(t *testing.T) {
	r := newRig(t)
	r.ws.guidance = projectGuidance
	view, err := r.svc.StartIn(t.Context(), regularTaskRequest())
	require.NoError(t, err)
	first := r.rt.last()
	first.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Bash", "Read"}, PermissionMode: "auto"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): regularTaskRequest().Task}})
	first.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	_, err = r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	resumed := r.rt.last()
	require.NotSame(t, first, resumed)
	require.True(t, resumed.spec.Resume)
	require.NotEmpty(t, resumed.spec.Prompt)
	require.Equal(t, first.spec.Prompt, resumed.spec.Prompt, "the CLI keeps an appended prompt only for the process it was given to")
}
