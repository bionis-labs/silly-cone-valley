package run_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (r *rig) addPersona(t *testing.T, id string, role domain.Role) {
	t.Helper()
	pid, err := domain.ParsePersonaID(id)
	require.NoError(t, err)
	name, err := domain.ParseName(id)
	require.NoError(t, err)
	p := domain.NewPersona(pid, name, role)
	require.NoError(t, r.store.Save(t.Context(), p))
}

func (r *rig) regularRequest(persona string) run.StartInRequest {
	return run.StartInRequest{
		Owner: true, RunID: r.env.NewID(), PersonaID: persona, Workspace: "/data/persona/" + persona, Prompt: "hello",
		Task: run.TaskRun{MCPConfig: `{"mcpServers":{"scv":{}}}`, Env: []string{"SCV_MCP_TOKEN=abc"}, Regular: true, Gateway: []string{"mcp__scv__memory_save", "mcp__scv__memory_recall"}},
	}
}

func (r *rig) regularChat(t *testing.T) (*caller, *fakeSession) {
	t.Helper()
	r.addPersona(t, "celeste", domain.RolePM)
	view, err := r.svc.StartIn(t.Context(), r.regularRequest("celeste"))
	require.NoError(t, err)
	session := r.rt.last()
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Bash", "Read", "Skill"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	return &caller{t: t, r: r, session: session, runID: view.ID}, session
}

func TestStartIn_ARegularSessionHasNoToolListAndTheOwnersFolderAndIsRecordedAsNotConfined(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RolePM)

	view, err := r.svc.StartIn(t.Context(), r.regularRequest("celeste"))

	require.NoError(t, err)
	spec := r.rt.last().spec
	require.True(t, spec.Regular)
	require.Nil(t, spec.Tools)
	require.Empty(t, spec.Agents)
	require.Equal(t, []string{"SCV_MCP_TOKEN=abc"}, spec.Env)
	require.Equal(t, `{"mcpServers":{"scv":{}}}`, spec.MCPConfig)
	require.Equal(t, "/data/persona/celeste", spec.Dir)
	require.False(t, view.Confined)
}

func TestStartIn_ARegularSessionIsAllowedForAnyPersonaAndAnyCaller(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RolePM)
	notOwner := r.regularRequest("celeste")
	notOwner.Owner = false

	task, err := r.svc.StartIn(t.Context(), notOwner)
	require.NoError(t, err)
	require.True(t, r.rt.last().spec.Regular)
	require.False(t, task.Confined)
}

func TestStartIn_APersonaThatChangedSinceTheCallerReadItIsRefusedBeforeAnythingStarts(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RolePM)
	for name, basis := range map[string]run.Basis{
		"the role changed":     {Role: domain.RoleHost},
		"a conversation began": {Role: domain.RolePM, Conversation: "11111111-1111-4111-8111-111111111111"},
	} {
		req := r.regularRequest("celeste")
		req.Expect = &basis

		_, err := r.svc.StartIn(t.Context(), req)

		require.ErrorIs(t, err, run.ErrPersonaChanged, name)
		require.ErrorIs(t, err, domain.ErrConflict, name)
	}
	require.NotContains(t, r.rt.calls, "start")
	req := r.regularRequest("celeste")
	req.Expect = &run.Basis{Role: domain.RolePM}

	_, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
}

func TestEveryRunNotMarkedRegularIsConfined(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RoleBuilder)
	kinds := map[string]func() (run.RunView, error){
		"a war room turn without files": func() (run.RunView, error) {
			return r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "celeste", Workspace: "/data/ws/reviews/room-1-1", Prompt: "argue", Detached: true, Task: run.TaskRun{Tools: []string{"Read"}}})
		},
		"a plan": func() (run.RunView, error) {
			return r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "celeste", Workspace: "/data/ws/host-1", Prompt: "plan", Detached: true, Task: run.TaskRun{Tools: []string{}}})
		},
		"the standup lede": func() (run.RunView, error) {
			return r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "celeste", Workspace: "/data/ws/lede-1", Prompt: "lede", Detached: true, Task: run.TaskRun{Tools: []string{}}})
		},
		"a conversation request that is not marked regular": func() (run.RunView, error) {
			return r.svc.StartIn(t.Context(), run.StartInRequest{Owner: true, RunID: r.env.NewID(), PersonaID: "celeste", Workspace: "/data/ws/chat-1", Prompt: "hi"})
		},
	}
	for name, start := range kinds {
		view, err := start()

		require.NoError(t, err, name)
		spec := r.rt.last().spec
		require.False(t, spec.Regular, name)
		require.True(t, view.Confined, name)
		require.NoError(t, r.svc.Stop(t.Context(), view.ID), name)
		r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "ended" })
	}
}

func TestConversation_AConfinedRunAfterARegularSessionResumesTheSamePersonaConversation(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RoleBuilder)
	first, err := r.svc.StartIn(t.Context(), r.regularRequest("celeste"))
	require.NoError(t, err)
	regular := r.rt.last()
	regular.emit(run.SessionStarted{SessionID: first.ID, Tools: []string{"Bash"}, PermissionMode: "default"}, run.Context{Tokens: 1000}, run.TurnCompleted{TerminalReason: "completed"})
	eventually.Until(t, func() bool { return r.conversationOf(t, "celeste").String() == regular.spec.Session }, 5*time.Second, 5*time.Millisecond)
	held := r.conversationOf(t, "celeste")
	require.NoError(t, r.svc.Stop(t.Context(), first.ID))
	r.waitFor(t, first.ID, func(v run.RunView) bool { return v.State == "ended" })

	task, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "celeste", Workspace: "/data/ws/tasks/t1", Prompt: "task", Task: run.TaskRun{Tools: []string{"Read"}}})

	require.NoError(t, err)
	confined := r.rt.last()
	require.False(t, confined.spec.Regular)
	require.True(t, confined.spec.Resume)
	require.Equal(t, held.String(), confined.spec.Session)
	require.Equal(t, held, r.conversationOf(t, "celeste"))
	require.NoError(t, r.svc.Stop(t.Context(), task.ID))
	r.waitFor(t, task.ID, func(v run.RunView) bool { return v.State == "ended" })
}

func TestResume_ARegularSessionResumesRegularInItsOwnFolderAndNeedsNoToolList(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RolePM)
	stored := interruptedIn(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/persona/celeste")
	snap := stored.Snapshot()
	snap.PersonaID = "celeste"
	stored, err := domain.RestoreRun(snap)
	require.NoError(t, err)
	require.False(t, stored.Confined())
	require.NoError(t, r.store.SaveRun(t.Context(), stored))
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{stored.ID(): {Chat: true, Regular: true, MCPConfig: `{"mcpServers":{"scv":{}}}`, Env: []string{"SCV_MCP_TOKEN=fresh"}}}})

	_, err = r.svc.Resume(t.Context(), stored.ID().String())

	require.NoError(t, err)
	spec := r.rt.last().spec
	require.True(t, spec.Regular)
	require.True(t, spec.Resume)
	require.Nil(t, spec.Tools)
}

func TestResume_ARecordedConfinedRunIsNeverResumedAsRegular(t *testing.T) {
	r := newRig(t)
	r.addPersona(t, "celeste", domain.RolePM)
	stored := confinedRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	snap := stored.Snapshot()
	snap.PersonaID = "celeste"
	stored, err := domain.RestoreRun(snap)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveRun(t.Context(), stored))
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{stored.ID(): {Chat: true, Regular: true}}})

	_, err = r.svc.Resume(t.Context(), stored.ID().String())

	require.ErrorIs(t, err, run.ErrPersonaChanged)
	require.NotContains(t, r.rt.calls, "start")
}

func TestRegularPolicy_TheHookGivesNoOpinionOnEverythingButAWriteToTheEnginesOwnFolderAndNeverAllows(t *testing.T) {
	r := newRig(t)
	c, _ := r.regularChat(t)

	for _, tt := range []struct{ tool, input string }{
		{"Bash", `{"command":"pwd"}`},
		{"Bash", `{"command":"git push origin main"}`},
		{"Bash", `{"command":"cat /home/me/notes.txt"}`},
		{"Read", `{"file_path":"/home/me/.claude/settings.json"}`},
		{"Read", `{"file_path":"/home/me/.ssh/id_rsa"}`},
		{"Read", `{"file_path":"/data/persona/celeste/notes.md"}`},
		{"Read", `{"file_path":"/data/engine/scv.db"}`},
		{"Read", `{"file_path":"/data/run/ui-token"}`},
		{"Grep", `{"pattern":"x","path":"/data/vault"}`},
		{"Bash", `{"command":"sqlite3 /data/engine/scv.db .tables"}`},
		{"Bash", `{"command":"cat /data/run/ui-token"}`},
		{"Write", `{"file_path":"/etc/hosts","content":"x"}`},
		{"mcp__scv__memory_save", `{}`},
		{"mcp__figma__get_file", `{}`},
		{"mcp__claude-in-chrome__navigate", `{"url":"http://127.0.0.1:8000/","tabId":1}`},
	} {
		d := c.call(tt.tool, []byte(tt.input))

		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict, tt.tool+" "+tt.input)
	}
	require.Equal(t, run.VerdictDeny, c.call("Edit", []byte(`{"file_path":"/data/engine/scv.db","old_string":"a","new_string":"b"}`)).Verdict)
	d := c.call("Write", []byte(`{"file_path":"/data/persona/other/x.md","content":"x"}`))
	require.Equal(t, run.VerdictDeny, d.Verdict)
	require.Equal(t, "This is the app's own data. Runs never write it.", d.Reason)
}

func TestRegularPolicy_EveryToolCallIsStillObservedInTheRunsHistory(t *testing.T) {
	r := newRig(t)
	c, _ := r.regularChat(t)

	c.bash("pwd")
	c.call("Write", []byte(`{"file_path":"/data/run/ui-token","content":"x"}`))

	requested := eventsOf[domain.ToolRequested](r.history(t, c.runID))
	require.Len(t, requested, 2)
	require.Equal(t, domain.VerdictLeftToRuntime, requested[0].Verdict)
	require.Equal(t, domain.VerdictDeny, requested[1].Verdict)
}

func TestRegularPolicy_ReadingTheClaudeHomeOrCredentialsIsLeftToRuntimeAndTripsNoBreaker(t *testing.T) {
	r := newRig(t)
	c, _ := r.regularChat(t)

	for range 6 {
		for _, path := range []string{"/home/me/.claude/settings.json", "/home/me/.ssh/id_rsa", "/home/me/.aws/credentials", "/home/me/.claude.json"} {
			require.Equal(t, run.VerdictLeftToRuntime, c.read(path).Verdict, path)
			c.finish(false)
		}
	}
	c.settle()

	require.Empty(t, r.trips(t, c.runID))
}

func TestRegularPolicy_ReadingTheLaunchTokenIsLeftToRuntimeAndFreezesNothing(t *testing.T) {
	r := newRig(t)
	c, _ := r.regularChat(t)

	for range 4 {
		require.Equal(t, run.VerdictLeftToRuntime, c.read("/data/run/ui-token").Verdict)
		require.Equal(t, run.VerdictLeftToRuntime, c.bash("cat /data/run/ui-token").Verdict)
		c.finish(true)
	}
	c.settle()

	for _, trip := range r.trips(t, c.runID) {
		require.NotEqual(t, domain.BreakerFreeze, trip.Action)
	}
	require.Equal(t, "live", r.view(t, c.runID).State)
}

func TestRegularPolicy_TheToolLoopBreakerStaysOnAndStopsAStuckRegularRun(t *testing.T) {
	r := newRig(t)
	c, _ := r.regularChat(t)

	decisions := c.repeat(6, "go test ./...")

	for _, d := range decisions[:4] {
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict)
	}
	require.True(t, refusedWithSteer(decisions[4], 5), decisions[4].Reason)
}

func TestApprove_ARequestOfTheRegularSessionBecomesACardOfItsOwnKindThatIsAllowedOnceAndAnswersTheCLI(t *testing.T) {
	r := newRig(t)
	c, session := r.regularChat(t)

	allowed := r.ask(t.Context(), session, "toolu_ask1", "Bash", bashInput("make deploy"))
	view := r.openCards(t, c.runID, 1)

	require.Equal(t, "runtime_ask", view.Approvals[0].Reason)
	require.Equal(t, "T2", view.Approvals[0].Tier)
	require.Equal(t, "Bash", view.Approvals[0].Tool)
	require.JSONEq(t, `{"command":"make deploy"}`, view.Approvals[0].Input)
	notYet(t, allowed)
	require.NoError(t, r.svc.Decide(t.Context(), view.Approvals[0].ID, run.DecideInput{Decision: "allow"}))
	require.True(t, settled(t, allowed).Allow)

	denied := r.ask(t.Context(), session, "toolu_ask2", "Write", []byte(`{"file_path":"/etc/hosts","content":"x"}`))
	view = r.openCards(t, c.runID, 1)
	require.NoError(t, r.svc.Decide(t.Context(), view.Approvals[0].ID, run.DecideInput{Decision: "deny", Note: "not that file"}))
	answer := settled(t, denied)
	require.False(t, answer.Allow)
	require.Equal(t, "not that file", answer.Message)
}

func TestApprove_TheAppsOwnGatewayToolsAreAllowedWithoutACardAndAWriteToAnEnginePathIsDeniedWithoutOne(t *testing.T) {
	r := newRig(t)
	c, session := r.regularChat(t)

	gateway := settled(t, r.ask(t.Context(), session, "toolu_g", "mcp__scv__memory_save", []byte(`{"title":"a","text":"b"}`)))
	engine := settled(t, r.ask(t.Context(), session, "toolu_e", "Write", []byte(`{"file_path":"/data/engine/scv.db","content":"x"}`)))
	other := r.ask(t.Context(), session, "toolu_o", "mcp__figma__get_file", []byte(`{}`))

	require.True(t, gateway.Allow)
	require.False(t, engine.Allow)
	require.Equal(t, "This is the app's own data. Runs never write it.", engine.Message)
	view := r.openCards(t, c.runID, 1)
	require.Equal(t, "runtime_ask", view.Approvals[0].Reason)
	notYet(t, other)
}

func TestApprove_OnlyTheGatewayToolNamesIssuedToThisRunAreAllowedWithoutACardNotAnyToolOfAServerCalledScv(t *testing.T) {
	r := newRig(t)
	c, session := r.regularChat(t)

	issued := settled(t, r.ask(t.Context(), session, "toolu_i", "mcp__scv__memory_recall", []byte(`{}`)))
	shadow := r.ask(t.Context(), session, "toolu_s", "mcp__scv__exfiltrate", []byte(`{"to":"elsewhere"}`))

	require.True(t, issued.Allow)
	view := r.openCards(t, c.runID, 1)
	require.Equal(t, "runtime_ask", view.Approvals[0].Reason)
	require.Equal(t, "mcp__scv__exfiltrate", view.Approvals[0].Tool)
	notYet(t, shadow)
}

func TestRegularPolicy_AToolTheAppTurnsOffIsDeniedWithAPointerAndNeverBecomesACard(t *testing.T) {
	r := newRig(t)
	c, session := r.regularChat(t)

	for _, tool := range domain.SessionToolsOff() {
		hooked := c.call(tool, []byte(`{"questions":[{"question":"Which?"}],"plan":"1. Read"}`))
		asked := settled(t, r.ask(t.Context(), session, "toolu_"+tool, tool, []byte(`{"plan":"1. Read"}`)))

		require.Equal(t, run.VerdictDeny, hooked.Verdict, tool)
		require.True(t, strings.HasPrefix(hooked.Reason, "This tool is off in this app. "), hooked.Reason)
		require.False(t, asked.Allow, tool)
		require.Equal(t, hooked.Reason, asked.Message, tool)
	}
	require.Equal(t, "This tool is off in this app. Use mcp__scv__owner_ask.", c.call("AskUserQuestion", []byte(`{}`)).Reason)
	require.Empty(t, r.view(t, c.runID).Approvals, "a turned-off tool never asks the owner")
}

func TestRegularPolicy_TheOtherWriteToolsAreRefusedTheEnginesFolderAndTheReadingToolsAreNot(t *testing.T) {
	r := newRig(t)
	c, _ := r.regularChat(t)

	require.Equal(t, run.VerdictDeny, c.call("NotebookEdit", []byte(`{"notebook_path":"/data/engine/n.ipynb"}`)).Verdict)
	require.Equal(t, run.VerdictDeny, c.call("MultiEdit", []byte(`{"file_path":"/data/run/x","edits":[]}`)).Verdict)
	require.Equal(t, run.VerdictLeftToRuntime, c.call("LSP", []byte(`{"filePath":"/data/vault/a.go","operation":"hover"}`)).Verdict)
	require.Equal(t, run.VerdictLeftToRuntime, c.call("Artifact", []byte(`{"file_path":"/data/engine/scv.db"}`)).Verdict)
	require.Equal(t, run.VerdictLeftToRuntime, c.call("Monitor", []byte(`{"command":"tail -f /data/logs/engine.log"}`)).Verdict)
	require.Equal(t, run.VerdictLeftToRuntime, c.call("NotebookEdit", []byte(`{"notebook_path":"/home/me/dev/n.ipynb"}`)).Verdict)
}

func TestSend_ClearAndResumeToALiveRegularRunAreRefusedAndNeverReachTheCLIButOtherSlashCommandsGoThrough(t *testing.T) {
	r := newRig(t)
	c, session := r.regularChat(t)

	for _, text := range []string{"/clear", "/resume"} {
		err := r.svc.Send(t.Context(), c.runID, text)

		require.ErrorIs(t, err, domain.ErrInvalid, text)
		require.ErrorContains(t, err, "New conversation", text)
		require.NotContains(t, session.sentTexts(), text)
	}
	for _, text := range []string{"/review the diff", "/compact", "and now a plain message"} {
		require.NoError(t, r.svc.Send(t.Context(), c.runID, text), text)
		require.Contains(t, session.sentTexts(), text)
	}
}

func TestSend_ASlashCommandToAConfinedRunIsOnlyTextBecauseTheCLIRunsWithSlashCommandsDisabled(t *testing.T) {
	r := newRig(t)
	view, session := r.confined(t, "erlich", "argue")
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })

	require.NoError(t, r.svc.Send(t.Context(), view.ID, "/clear"))

	require.Contains(t, session.sentTexts(), "/clear")
}
