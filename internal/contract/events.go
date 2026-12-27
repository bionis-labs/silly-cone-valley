package contract

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	sampleRunID      = "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	sampleApprovalID = "11111111-1111-4111-8111-111111111111"
	sampleSessionID  = domain.SessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	sampleMessageID  = domain.MessageID("33333333-3333-4333-8333-333333333333")
	sampleSuggestion = domain.SuggestionID("44444444-4444-4444-8444-444444444444")
)

var sampleAt = time.Date(2026, 11, 25, 12, 30, 15, 123456000, time.UTC)

func SampleRun(t testing.TB) domain.Run {
	t.Helper()
	id, err := domain.ParseRunID(sampleRunID)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/run-1")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	r, _ := domain.StartRunInSession(id, "erlich", workspace, model, 0, true, "", false, sampleAt)
	return r
}

func SampleEvents(t testing.TB) []domain.Event {
	t.Helper()
	run := SampleRun(t)
	id := run.ID()
	approval := domain.ApprovalID(sampleApprovalID)
	name, err := domain.ParseName("Erlich Bachman")
	require.NoError(t, err)
	renamed, err := domain.ParseName("Erlich B.")
	require.NoError(t, err)
	dinesh, err := domain.ParseName("Dinesh")
	require.NoError(t, err)
	celeste, err := domain.ParseName("Celeste")
	require.NoError(t, err)
	brief, err := domain.ParsePersonaBrief("Keep it short.\nTalk plainly.")
	require.NoError(t, err)
	return slices.Concat([]domain.Event{
		domain.PersonaCreated{PersonaID: "erlich", Name: name, Role: domain.RoleHost, At: sampleAt},
		domain.PersonaUpdated{PersonaID: "erlich", From: name, To: renamed, At: sampleAt},
		domain.PersonaCreated{PersonaID: "celeste", Name: celeste, Role: domain.RolePM, Brief: brief, At: sampleAt},
		domain.PersonaDismissed{PersonaID: "dinesh", At: sampleAt},
		domain.PersonaRehired{PersonaID: "dinesh", Name: dinesh, Role: domain.RoleBuilder, At: sampleAt},
		domain.PersonaRehired{PersonaID: "celeste", Name: celeste, Role: domain.RolePM, At: sampleAt},
		domain.PersonaRoleChanged{PersonaID: "celeste", From: domain.RolePM, To: domain.RoleHost, At: sampleAt},
		domain.PersonaDeskSet{PersonaID: "celeste", To: "stealth-garage-3-4", At: sampleAt},
		domain.PersonaDeskSet{PersonaID: "celeste", From: "stealth-garage-3-4", At: sampleAt},
		domain.PersonaBriefSet{PersonaID: "celeste", Brief: brief, At: sampleAt},
		domain.PersonaLookSet{PersonaID: "celeste", Look: sampleLook(t), At: sampleAt},
		domain.PersonaLookSet{PersonaID: "celeste", At: sampleAt},
		domain.OwnerLookSet{Look: sampleLook(t), At: sampleAt},
		domain.OwnerLookSet{At: sampleAt},
		domain.NeedSnoozed{Key: "approval:a1", Until: sampleAt.Add(4 * time.Hour), At: sampleAt},
		domain.NeedWoken{Key: "approval:a1", At: sampleAt},
		domain.PersonaTitleSet{PersonaID: "celeste", JobTitle: sampleTitle(t), At: sampleAt},
		domain.PersonaTitleSet{PersonaID: "celeste", At: sampleAt},
		domain.PersonaPropsSet{PersonaID: "celeste", DeskProps: sampleProps(t), At: sampleAt},
		domain.PersonaPropsSet{PersonaID: "celeste", At: sampleAt},
		domain.PersonaMemorySet{PersonaID: "celeste", NotesEnabled: false, At: sampleAt},
		domain.PersonaMemorySet{PersonaID: "celeste", NotesEnabled: true, At: sampleAt},
		domain.PersonaMemorySet{PersonaID: "celeste", NotesEnabled: true, Proposals: true, At: sampleAt},
		domain.PersonaSetupSet{PersonaID: "gilfoyle", OwnSetup: true, At: sampleAt},
		domain.PersonaSetupSet{PersonaID: "gilfoyle", At: sampleAt},
		domain.PersonaChromeSet{PersonaID: "gilfoyle", Chrome: domain.ChromeOn, At: sampleAt},
		domain.PersonaChromeSet{PersonaID: "gilfoyle", Chrome: domain.ChromeOff, At: sampleAt},
		domain.PersonaChromeSet{PersonaID: "gilfoyle", At: sampleAt},
		domain.PersonaRuntimeSet{PersonaID: "gilfoyle", Runtime: domain.RuntimeCodex, At: sampleAt},
	}, pendingSamples(), []domain.Event{
		domain.NoteProposed{ProposalID: "00000000-0000-4000-8000-000000000001", PersonaID: "gilfoyle", RunID: id, Title: "Reviews", Text: "Ask for a failing test first.", At: sampleAt},
		domain.NoteAccepted{ProposalID: "00000000-0000-4000-8000-000000000001", PersonaID: "gilfoyle", RecordID: "personas/gilfoyle/notes/20261125-120000-reviews", At: sampleAt},
		domain.NoteRejected{ProposalID: "00000000-0000-4000-8000-000000000002", PersonaID: "gilfoyle", Reason: "Too vague.", At: sampleAt},
	}, askSamples(id), shareSamples(id), progressSamples(id), confirmationSamples(), []domain.Event{
		domain.ConversationStarted{PersonaID: "erlich", Session: sampleSessionID, At: sampleAt},
		domain.ConversationEnded{PersonaID: "erlich", Session: sampleSessionID, At: sampleAt},
		domain.MessageQueued{PersonaID: "erlich", MessageID: sampleMessageID, Text: "while you plan, what about the logo?", At: sampleAt},
		domain.MessageDelivered{PersonaID: "erlich", MessageID: sampleMessageID, RunID: id, At: sampleAt},
		domain.GoalSuggested{PersonaID: "erlich", SuggestionID: sampleSuggestion, Brief: "Add a logo to the landing page", At: sampleAt},
		domain.GoalSuggested{PersonaID: "erlich", SuggestionID: sampleSuggestion, Brief: "Redo the header", From: "dinesh", ProjectID: "11111111-1111-4111-8111-111111111111", At: sampleAt},
		domain.SuggestionResolved{PersonaID: "erlich", SuggestionID: sampleSuggestion, Outcome: domain.SuggestionAccepted, GoalID: domain.GoalID(sampleGoalID), At: sampleAt},
		domain.RunStarted{RunID: id, PersonaID: "erlich", Workspace: "/data/ws/run-1", Model: "haiku", Window: 200000, Confined: true, Session: sampleSessionID.String(), ResumesSession: true, Skills: []domain.OfferedSkill{{ID: "small-changes", Hash: "0123456789abcdef"}}, At: sampleAt},
		domain.RunInitValidated{RunID: id, CLIVersion: "2.1.332", Tools: []string{"Read", "Bash"}, PermissionMode: "default", At: sampleAt},
		domain.RunMessage{RunID: id, Role: domain.RoleAssistant, Text: "Résumé: \"quoted\" and <tagged> text\nwith a newline", At: sampleAt},
		domain.RunTurnCompleted{RunID: id, IsError: true, TerminalReason: "aborted_tools", Turns: 3, Usage: domain.TokenUsage{Input: 11, Output: 22, CacheRead: 33, CacheWrite: 44, CostUSD: 0.0125}, Context: 55, At: sampleAt},
		domain.RunCompacted{RunID: id, Result: domain.CompactionDone, PreTokens: 123456, Detail: "auto", At: sampleAt},
		domain.RunTurnInterrupted{RunID: id, Escalated: true, At: sampleAt},
		domain.RunInterrupted{RunID: id, Reason: domain.InterruptEngineRestart, At: sampleAt},
		domain.RunHibernated{RunID: id, At: sampleAt},
		domain.RunResumed{RunID: id, CLIVersion: "2.1.333", Note: "Claude Code started this run in the \"default\" permission mode instead of auto mode, so it may ask you before it uses a tool.", At: sampleAt},
		domain.RunEnded{RunID: id, Outcome: domain.OutcomeAuthFailed, ExitCode: 1, Swept: 2, At: sampleAt},
		domain.ToolRequested{RunID: id, ToolUseID: "toolu_1", Tool: "Bash", Input: `{"command":"rm -rf build"}`, InputHash: "ab12", Verdict: domain.VerdictAsk, Tier: domain.TierT2, At: sampleAt},
		domain.ToolCompleted{RunID: id, ToolUseID: "toolu_1", IsError: true, Size: 512, Preview: "rm: build: Permission denied", At: sampleAt},
		domain.ApprovalOpened{RunID: id, ApprovalID: approval, ToolUseID: "toolu_1", Tool: "Bash", Input: `{"command":"rm -rf build"}`, Hash: "ab12", Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk, ExpiresAt: sampleAt.Add(domain.ApprovalLifetime), At: sampleAt},
		domain.ApprovalDecided{RunID: id, ApprovalID: approval, ToolUseID: "toolu_1", Decision: domain.ApprovalDenied, Note: "not this one", At: sampleAt},
		domain.ApprovalOpened{RunID: id, ApprovalID: approval, ToolUseID: "toolu_3", Tool: "Bash", Input: `{"command":"touch x.txt"}`, Hash: "ef56", Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk, Rules: []string{"Bash(touch x.txt)", "Read(//tmp/**)"}, Keeps: []domain.ApprovalKeep{domain.KeepTask, domain.KeepAlways}, ExpiresAt: sampleAt.Add(domain.ApprovalLifetime), At: sampleAt},
		domain.ApprovalDecided{RunID: id, ApprovalID: approval, ToolUseID: "toolu_3", Decision: domain.ApprovalAllowed, Keep: domain.KeepTask, Rules: []string{"Bash(touch x.txt)", "Read(//tmp/**)"}, At: sampleAt},
		domain.ApprovalDecided{RunID: id, ApprovalID: approval, ToolUseID: "toolu_4", Decision: domain.ApprovalAllowed, At: sampleAt},
		domain.ApprovalExpired{RunID: id, ApprovalID: approval, ToolUseID: "toolu_1", Reason: domain.CloseTurnEnded, At: sampleAt},
		domain.RuntimeUnknownEvent{RunID: id, Raw: `{"type":"mystery"}`, At: sampleAt},
		domain.RunBreakerTripped{RunID: id, Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Bash", Count: 8, Detail: "repeated the same call 8 times", Enforced: true, At: sampleAt},
		domain.ToolRequested{RunID: id, ToolUseID: "toolu_2", Tool: "Read", Input: `{"file_path":"/home/me/.ssh/id_rsa"}`, InputHash: "cd34", Verdict: domain.VerdictDeny, Tier: domain.TierT4, At: sampleAt},
	}, sampleModelEvents(), sampleScheduleEvents(t))
}

func pendingSamples() []domain.Event {
	return []domain.Event{
		domain.PersonaSendHomePending{PersonaID: "dinesh", At: sampleAt},
		domain.PersonaSendHomeDropped{PersonaID: "dinesh", Reason: domain.DropHired, At: sampleAt},
		domain.PersonaRolePending{PersonaID: "erlich", Role: domain.RoleBuilder, At: sampleAt},
		domain.PersonaRoleDropped{PersonaID: "erlich", Reason: domain.DropCancelled, At: sampleAt},
		domain.PersonaHostSwapPending{PersonaID: "celeste", OldHostRole: domain.RoleBuilder, At: sampleAt},
		domain.PersonaHostSwapDropped{PersonaID: "celeste", Reason: domain.DropRefused, Note: "Celeste is the only pm. Pick pm for Erlich, or add another pm first.", At: sampleAt},
		domain.PersonaHostSwapDropped{PersonaID: "celeste", Reason: domain.DropCancelled, At: sampleAt},
	}
}

const (
	sampleProjectID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	sampleTaskID    = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	sampleTaskID2   = "8a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	sampleCommit    = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	sampleTree      = "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"
)

func SampleWorkEvents(t testing.TB) []domain.Event {
	t.Helper()
	fetched := domain.TaskPageFetched{
		TaskScope: domain.TaskScope{TaskID: sampleTaskID}, RunID: sampleRunID, Requested: "https://example.org/a/docs/limits", Final: "https://www.example.org/a/docs/limits/", Status: 200, At: sampleAt,
	}
	reviewed := domain.TaskReviewPageFetched{
		TaskScope: domain.TaskScope{TaskID: sampleTaskID}, RunID: sampleRunID, Requested: "https://www.example.org/a/docs/limits/", Final: "https://www.example.org/a/docs/limits/", Status: 200, At: sampleAt,
	}
	gateFailures := domain.TaskBreakerTripped{
		TaskScope: domain.TaskScope{TaskID: sampleTaskID}, Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: 3, Detail: "three gate failures in a row", Enforced: true, At: sampleAt,
	}
	firstRunClosed := domain.FirstRunClosed{State: domain.FirstRunSkipped, At: sampleAt}
	return slices.Concat(sampleTaskEvents(t), SampleGoalEvents(t), []domain.Event{fetched, reviewed, gateFailures, firstRunClosed}, sampleAutoApprovalEvents(), SampleRoomEvents())
}

const sampleRoomID = "6d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

func SampleRoomEvents() []domain.Event {
	room := domain.RoomScope{RoomID: sampleRoomID}
	trigger := domain.RoomTrigger{Kind: domain.RoomTriggerMergeConflict, TaskID: sampleTaskID, OtherTaskID: sampleTaskID2, GoalID: sampleGoalID, ProjectID: sampleProjectID, Attempt: 2}
	return []domain.Event{
		domain.RoomOpened{
			RoomScope: room, Trigger: trigger, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich",
			Topic: "Merge conflict on Rate limit: <internal/api/server.go>", Facts: "Both tasks changed internal/api/server.go. Résumé: \"quoted\"", State: domain.RoomStateOpen, At: sampleAt,
		},
		domain.RoomSaid{
			RoomScope: room, Turn: 1, Part: domain.RoomPartStatement, Persona: "dinesh", Run: sampleRunID, Round: 1, Stance: domain.RoomStancePropose,
			Text: "Keep my handler and rebase the other task <on it>.", Refs: []string{"internal/api/server.go:42"}, At: sampleAt,
		},
		domain.RoomTurnFailed{RoomScope: room, Turn: 2, Run: sampleRunID, Reason: "the turn ended without its tool call", At: sampleAt},
		domain.RoomDecided{
			RoomScope: room, Decision: "Keep one handler.", Rationale: "Both parties wanted a single route.", By: domain.RoomByOwner,
			Replaces: "decisions/2026-11-30-war-room", At: sampleAt,
		},
		domain.RoomEscalated{RoomScope: room, Reason: "Gilfoyle objected: it leaves the scope.", At: sampleAt},
		domain.RoomClosed{RoomScope: room, By: domain.RoomByEngine, Reason: "the task was cancelled", At: sampleAt},
		domain.TaskMergeFailed{TaskScope: domain.TaskScope{TaskID: sampleTaskID}, Root: "web", Report: "conflict in <internal/api/server.go>", Conflicts: []string{"internal/api/server.go", "internal/api/limit.go"}, Base: sampleTree, At: sampleAt},
	}
}

func sampleScheduleEvents(t testing.TB) []domain.Event {
	t.Helper()
	return []domain.Event{
		domain.ScheduleSaved{ScheduleID: scheduleOne, Definition: sampleScheduleInput(), By: domain.ScheduleByHost, At: sampleAt},
		domain.ScheduleSaved{ScheduleID: scheduleTwo, Definition: sampleDailyInput(), By: domain.ScheduleByOwner, At: sampleAt},
		domain.ScheduleSwitched{ScheduleID: scheduleOne, On: false, At: sampleAt},
		domain.ScheduleRemoved{ScheduleID: scheduleTwo, At: sampleAt},
		domain.ScheduleFired{ScheduleID: scheduleOne, GoalID: sampleGoalID, At: sampleAt},
		domain.ScheduleFired{ScheduleID: scheduleTwo, At: sampleAt},
		domain.GoalSubmitted{GoalScope: domain.GoalScope{GoalID: sampleGoalID}, ProjectID: sampleProjectID, Brief: "Fix the errors.", RootBases: sampleBases(t), ScheduleID: scheduleOne, At: sampleAt},
	}
}

func sampleModelEvents() []domain.Event {
	return []domain.Event{
		domain.PersonaModelSet{PersonaID: "celeste", To: domain.ModelTierDeep, At: sampleAt},
		domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierDeep, To: domain.ModelTierFast, At: sampleAt},
		domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierFast, At: sampleAt},
		domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierFast, Name: domain.RestoreModelName("claude-haiku-4-5"), At: sampleAt},
		domain.PersonaModelSet{PersonaID: "celeste", FromName: domain.RestoreModelName("claude-haiku-4-5"), At: sampleAt},
	}
}

func sampleAutoApprovalEvents() []domain.Event {
	goal := domain.GoalScope{GoalID: sampleGoalID}
	return []domain.Event{
		domain.ProjectAutoApprovalSet{ProjectID: sampleProjectID, Settings: domain.AutoApprovalSettingsInput{On: true, MaxItems: 6, MaxSize: "L", Kinds: []string{"code", "research"}, HoldSeconds: 45}, At: sampleAt},
		domain.ProjectRootAdded{ProjectID: sampleProjectID, Root: "docs", Kind: domain.RootRepository, Repository: "/data/docs", Branch: "trunk", At: sampleAt},
		domain.ProjectRootAdded{ProjectID: sampleProjectID, Root: "notes", Kind: domain.RootFolder, Repository: "/data/notes", At: sampleAt},
		domain.ProjectRootChanged{ProjectID: sampleProjectID, Root: "docs", Branch: "release", At: sampleAt},
		domain.ProjectRootRemoved{ProjectID: sampleProjectID, Root: "docs", At: sampleAt},
		domain.GoalAutoApprovalHeld{GoalScope: goal, Until: sampleAt.Add(domain.DefaultAutoApproval().Hold()), At: sampleAt},
		domain.GoalAutoApprovalStopped{GoalScope: goal, At: sampleAt},
		domain.GoalAmendmentProposed{GoalScope: goal, Amendment: sampleAmendmentInput(), At: sampleAt},
		domain.GoalAmendmentRejected{GoalScope: goal, Note: "Not now. <tag>", At: sampleAt},
		domain.GoalAmended{
			GoalScope: goal, Amendment: sampleAmendmentInput(), TaskIDs: []domain.TaskID{sampleTaskID}, By: domain.ApprovedByEngine,
			Note: "Approved automatically by Erlich <B.>: 1 added, 1 dropped, rule: project auto-approval", At: sampleAt,
		},
		domain.GoalApproved{
			GoalScope: goal, TaskIDs: []domain.TaskID{sampleTaskID}, By: domain.ApprovedByEngine,
			Note: "Approved automatically by Erlich <B.>: 1 item, size S, rule: project auto-approval", At: sampleAt,
		},
	}
}

func samplePullTarget(t testing.TB) domain.PullTarget {
	t.Helper()
	target, err := domain.ParsePullTarget("https://github.com/o/r/pull/3", "feature/version", "repo")
	require.NoError(t, err)
	return target
}

func sampleBases(t testing.TB) []domain.RootCommit {
	t.Helper()
	repo, err := domain.ParseGitHash(sampleCommit)
	require.NoError(t, err)
	web, err := domain.ParseGitHash(sampleTree)
	require.NoError(t, err)
	return []domain.RootCommit{{Root: "repo", Commit: repo}, {Root: "web", Commit: web}}
}

func sampleDelivery(t testing.TB) []domain.RootSubject {
	t.Helper()
	subject, err := domain.ParseSubject(sampleCommit, sampleTree)
	require.NoError(t, err)
	return []domain.RootSubject{{Root: "repo"}, {Root: "web", Subject: subject}}
}

func sampleFolderDelivery(t testing.TB) []domain.RootSubject {
	t.Helper()
	subject, err := domain.ParseSubject(sampleCommit, sampleTree)
	require.NoError(t, err)
	changes := domain.FolderChanges{Added: []string{"2026/plan.md"}, Changed: []string{"index.md", "run.sh"}, Removed: []string{"old notes.md"}, Left: 3}
	return []domain.RootSubject{{Root: "repo", Subject: subject}, {Root: "notes", Subject: subject, Changes: changes}}
}

func sampleLandings(t testing.TB, branch string) []domain.RootLanding {
	t.Helper()
	b, err := domain.ParseBranch(branch)
	require.NoError(t, err)
	repo, err := domain.ParseLanding(b, true, "https://github.com/o/r/pull/1", "https://github.com/o/r/compare/x")
	require.NoError(t, err)
	web, err := domain.ParseLanding(b, true, "", "https://github.com/o/web/compare/x")
	require.NoError(t, err)
	return []domain.RootLanding{{Root: "repo", Landing: repo}, {Root: "web", Landing: web}}
}

func sampleTaskEvents(t testing.TB) []domain.Event {
	t.Helper()
	name, err := domain.ParseName("Silly-Cone Valley")
	require.NoError(t, err)
	task := domain.TaskScope{TaskID: sampleTaskID}
	contract := domain.ContractRecord{
		Title: "Add rate limiting", Objective: "Requests over 100 per minute get HTTP 429. Résumé: \"quoted\"",
		Criteria: []string{"Above the limit returns 429.", "Limits are configurable."}, Constraints: []string{"Keep endpoint signatures."}, Scope: []string{"internal/api/**"},
	}
	return []domain.Event{
		domain.ProjectAdded{ProjectID: sampleProjectID, Name: name, Root: "repo", Kind: domain.RootRepository, Repository: "/data/repo", BaseBranch: "main", At: sampleAt},
		domain.ProjectAdded{ProjectID: sampleProjectID, Name: name, Root: "notes", Kind: domain.RootFolder, Repository: "/data/notes", At: sampleAt},
		domain.TaskCreated{TaskScope: task, ProjectID: sampleProjectID, Contract: contract, At: sampleAt},
		domain.TaskEdited{TaskScope: task, Contract: domain.ContractRecord{Title: "Renamed"}, At: sampleAt},
		domain.TaskEdited{TaskScope: task, Contract: domain.ContractRecord{Title: "Renamed"}, Role: domain.RoleQA, At: sampleAt},
		domain.TaskMadeReady{TaskScope: task, At: sampleAt},
		domain.TaskStarted{TaskScope: task, RunID: sampleRunID, PersonaID: "erlich", Attempt: 2, Bases: sampleBases(t), At: sampleAt},
		domain.TaskSubmitted{TaskScope: task, RunID: sampleRunID, Commit: sampleCommit, Tree: sampleTree, Delivery: sampleDelivery(t), Bases: sampleBases(t), At: sampleAt, Checklist: []domain.ChecklistEntry{
			{Criterion: "a1", Met: true, Evidence: "TestLimit"}, {Criterion: "a2", Met: false, Evidence: "not yet <done>"},
		}},
		domain.TaskSubmitted{TaskScope: task, RunID: sampleRunID, Commit: sampleCommit, Tree: sampleTree, Delivery: sampleFolderDelivery(t), At: sampleAt},
		domain.TaskBlocked{TaskScope: task, RunID: sampleRunID, Reason: "need the API key", At: sampleAt},
		domain.TaskNoted{TaskScope: task, RunID: sampleRunID, Text: "halfway there <3>", At: sampleAt},
		domain.TaskReleased{TaskScope: task, RunID: sampleRunID, Reason: domain.ReleaseRunStopped, At: sampleAt},
		domain.TaskChangesRequested{TaskScope: task, Gate: "test", Commit: sampleCommit, At: sampleAt},
		domain.TaskSentBack{TaskScope: task, Commit: sampleCommit, Comments: []domain.LineComment{{Path: "a b.go", Side: "old", Line: 3, Quote: "x := 1", Text: "Keep it"}}, At: sampleAt},
		domain.TaskVerified{TaskScope: task, Commit: sampleCommit, At: sampleAt},
		domain.TaskVerified{TaskScope: task, Commit: sampleCommit, Review: domain.ReviewNone, At: sampleAt},
		domain.TaskReviewSet{TaskScope: task, From: domain.ReviewNone, To: domain.ReviewFull, By: domain.ChosenByEngine, Reason: "web: \"a_test.go\" was emptied <here>", At: sampleAt},
		domain.TaskReviewSet{TaskScope: task, From: domain.ReviewFull, To: domain.ReviewLight, By: domain.ChosenByOwner, At: sampleAt},
		domain.TaskReviewSet{TaskScope: task, From: domain.ReviewLight, To: domain.ReviewLight, By: domain.ChosenByBuilder, Consults: []domain.ConsultRecord{{Role: domain.RoleUX, Ask: "Does the \"empty\" state <say> what to do next?"}}, At: sampleAt},
		domain.TaskLanded{TaskScope: task, Landings: sampleLandings(t, "scv/"+sampleTaskID), At: sampleAt},
		domain.TaskDelivered{TaskScope: task, Landings: sampleLandings(t, "scv/"+sampleTaskID), At: sampleAt},
		domain.TaskFrozen{TaskScope: task, Reason: "breaker tripped", At: sampleAt},
		domain.TaskUnfrozen{TaskScope: task, At: sampleAt},
		domain.TaskDeferred{TaskScope: task, At: sampleAt},
		domain.TaskUndeferred{TaskScope: task, At: sampleAt},
		domain.TaskCancelled{TaskScope: task, At: sampleAt},
		domain.ReceiptRecorded{TaskScope: task, ReceiptID: "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", Root: "web", Gate: "guard", Commit: sampleCommit, Verdict: domain.VerdictFail, At: sampleAt},
		domain.TaskCreated{TaskScope: task, ProjectID: sampleProjectID, Contract: domain.ContractRecord{
			Title: "Fix the limit", Objective: "The limit is 100.", Criteria: []string{"The limit is 100."},
		}, WorkType: domain.WorkFix, Owner: "erlich", Size: domain.SizeXL, Review: domain.ReviewRecord{Level: domain.ReviewLight, By: domain.ChosenByOwner}, At: sampleAt},
	}
}

const sampleGoalID = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

func SampleGoalEvents(t testing.TB) []domain.Event {
	t.Helper()
	goal := domain.GoalScope{GoalID: sampleGoalID}
	task := domain.TaskScope{TaskID: sampleTaskID}
	plan := domain.PlanInput{
		Rationale: "Endpoint first, then the docs. Résumé: \"quoted\"",
		Items: []domain.PlanItemInput{
			{Key: "endpoint", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "Add /version", Objective: "Serve the version.", Criteria: []string{"GET /version returns 200."}, Scope: []string{"internal/api/**"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
			{Key: "docs", Role: "builder", Size: "S", DependsOn: []string{"endpoint"}, Contract: domain.ContractInput{Title: "Document it", Objective: "One README line.", Criteria: []string{"README mentions /version."}, Constraints: []string{"Keep it short."}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}},
		},
	}
	return []domain.Event{
		domain.GoalSubmitted{GoalScope: goal, ProjectID: sampleProjectID, Brief: "Add a /version endpoint. <with> a test", RootBases: sampleBases(t), At: sampleAt},
		domain.GoalSubmitted{GoalScope: goal, ProjectID: sampleProjectID, Brief: "Fix the failing check.", RootBases: sampleBases(t), PullTarget: samplePullTarget(t), At: sampleAt},
		domain.GoalPlanProposed{GoalScope: goal, Plan: plan, At: sampleAt},
		domain.GoalPlanFailed{GoalScope: goal, Problem: "the host did not answer", At: sampleAt},
		domain.GoalPlanSentBack{GoalScope: goal, Note: "split the docs from the code", At: sampleAt},
		domain.GoalApproved{GoalScope: goal, TaskIDs: []domain.TaskID{sampleTaskID, sampleTaskID2}, By: domain.ApprovedByOwner, At: sampleAt},
		domain.GoalReady{GoalScope: goal, At: sampleAt},
		domain.GoalShipped{GoalScope: goal, Landings: sampleLandings(t, "scv/goal-"+sampleGoalID), At: sampleAt},
		domain.GoalDelivered{GoalScope: goal, Landings: sampleLandings(t, "scv/goal-"+sampleGoalID), At: sampleAt},
		domain.GoalCancelled{GoalScope: goal, At: sampleAt},
		domain.GoalTaskCreated{TaskScope: task, ProjectID: sampleProjectID, GoalID: sampleGoalID, Deps: []domain.TaskID{sampleTaskID2}, Role: domain.RoleBuilder, Size: domain.SizeM, Priority: 2, Contract: domain.ContractRecord{
			Title: "Add /version", Objective: "Serve the version.", Criteria: []string{"GET /version returns 200."}, Scope: []string{"internal/api/**"},
		}, At: sampleAt},
		domain.TaskMerged{TaskScope: task, GoalID: sampleGoalID, Commit: sampleCommit, At: sampleAt},
		domain.TaskMergeFailed{TaskScope: task, Root: "repo", Report: "conflict in <internal/api/server.go>", Base: sampleTree, At: sampleAt},
		domain.TaskReviewWaiting{TaskScope: task, Commit: sampleCommit, Role: domain.RoleUX, At: sampleAt},
		domain.TaskCheckStalled{TaskScope: task, Gate: "review", Commit: sampleCommit, Reason: "no reviewer is free <now>", At: sampleAt},
		domain.GoalReplanning{GoalScope: goal, At: sampleAt},
		domain.GoalRootAdded{GoalScope: goal, Root: "docs", Commit: sampleCommit, At: sampleAt},
		domain.GoalReplied{GoalScope: goal, Answer: "It lives in `internal/limit`; <b>nothing</b> to build.\n\n- one\n- two", At: sampleAt},
		domain.GoalPlanProposed{GoalScope: goal, Plan: domain.PlanInput{Rationale: "A contract first.", Items: []domain.PlanItemInput{
			{Key: "contract", Kind: "document", Role: "architect", Size: "S", Contract: domain.ContractInput{Title: "Write the contract", Objective: "One page.", Criteria: []string{"The page names the limits."}, Scope: []string{"docs/**"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}, Consults: []domain.ConsultInput{{Role: "legal", Ask: "Does the contract name the licence?"}}},
		}, TeamNeeds: []domain.TeamNeedInput{{Role: "builder", Count: 2, Reason: "Two code tasks can run side by side."}}}, At: sampleAt},
		domain.GoalTaskCreated{TaskScope: task, ProjectID: sampleProjectID, GoalID: sampleGoalID, Role: domain.RoleArchitect, Kind: domain.KindDocument, Size: domain.SizeS, Priority: 3, Contract: domain.ContractRecord{
			Title: "Write the contract", Objective: "One page.", Criteria: []string{"The page names the limits."}, Scope: []string{"docs/**"},
		}, Review: domain.ReviewRecord{Level: domain.ReviewNone, By: domain.ChosenByHost, Reason: "A one-page note, \"résumé\" <short>.", Consults: []domain.ConsultRecord{{Role: domain.RoleLegal, Ask: "Does the contract name the licence?"}}}, At: sampleAt},
		domain.TaskPublished{TaskScope: task, GoalID: sampleGoalID, Record: "research/2026-11-27-compare-libraries", Commit: sampleCommit, At: sampleAt},
		domain.GoalPublished{GoalScope: goal, At: sampleAt},
	}
}

func confirmationSamples() []domain.Event {
	const shipped, denied = domain.ConfirmationID("00000000-0000-4000-8000-0000000000c1"), domain.ConfirmationID("00000000-0000-4000-8000-0000000000c2")
	return []domain.Event{
		domain.ConfirmationRequested{ConfirmationID: shipped, Command: "goal.ship", Payload: `{"goal_id":"goal-1"}`, ArgsDigest: domain.DigestOf([]byte(`goal.ship`)), Text: "Push the goal branch “scv/goal-1” of project “Pied Piper” to its remote and open a draft pull request.", At: sampleAt},
		domain.ConfirmationRequested{ConfirmationID: denied, Command: "approval.decide", Payload: `{"approval_id":"a1","decision":"allow"}`, ArgsDigest: domain.DigestOf([]byte(`approval.decide`)), Text: "Allow “Dinesh” to push.\ngit push ⏎ <U+202E>", PersonaID: "dinesh", ApprovalID: "00000000-0000-4000-8000-0000000000a1", At: sampleAt},
		domain.ConfirmationDecided{ConfirmationID: shipped, Decision: domain.ConfirmationAllow, At: sampleAt},
		domain.ConfirmationFinished{ConfirmationID: shipped, Outcome: domain.ConfirmationOK, At: sampleAt},
		domain.ConfirmationDecided{ConfirmationID: denied, Decision: domain.ConfirmationDeny, At: sampleAt},
		domain.ConfirmationFinished{ConfirmationID: shipped, Outcome: domain.ConfirmationFailed, Reason: "The goal is not ready to push.", At: sampleAt},
		domain.SettingsChanged{Key: domain.LiveMaxLive, To: "2", At: sampleAt},
		domain.SettingsChanged{Key: domain.LiveModelFast, From: "claude-haiku-4-5", At: sampleAt},
	}
}

func progressSamples(run domain.RunID) []domain.Event {
	items := []domain.ProgressItem{{Text: "Read the store", State: domain.ProgressDone}, {Text: "Write the \"cache\" tests <é>", State: domain.ProgressDoing}, {Text: "Wire it", State: domain.ProgressPending}, {Text: "Ask about eviction", State: domain.ProgressBlocked}}
	return []domain.Event{
		domain.ProgressSet{PersonaID: "dinesh", RunID: run, TaskID: "task-1", Items: items, At: sampleAt},
		domain.ProgressSet{PersonaID: "erlich", RunID: run, Items: items[:1], At: sampleAt},
		domain.RunBackgroundChanged{RunID: run, Work: []domain.BackgroundWork{{ID: "b1", Description: "npm run dev", StartedAt: sampleAt}}, At: sampleAt},
		domain.RunBackgroundChanged{RunID: run, Work: []domain.BackgroundWork{}, At: sampleAt},
	}
}

func askSamples(run domain.RunID) []domain.Event {
	const question, plan = domain.AskID("00000000-0000-4000-9000-000000000001"), domain.AskID("00000000-0000-4000-9000-000000000002")
	body := domain.AskBody{Items: []domain.AskItem{{
		Header: "Database", Question: "Which database?", Recommended: []string{"SQLite"},
		Options: []domain.AskOption{{Label: "SQLite", Description: "One file.", Preview: "  a\nb"}, {Label: "Postgres", Description: "A server."}},
	}}}
	return []domain.Event{
		domain.AskOpened{AskID: question, Kind: domain.AskQuestion, PersonaID: "dinesh", RunID: run, TaskID: "task-1", GoalID: "goal-1", AskedIn: domain.AskedInTask, Body: body, Why: "The cache needs a store.", Blocking: true, DecideBy: sampleAt.Add(time.Hour), At: sampleAt},
		domain.AskOpened{AskID: plan, Kind: domain.AskPlan, PersonaID: "erlich", RunID: run, AskedIn: domain.AskedInConversation, Body: domain.AskBody{Title: "Cache layer", Plan: "1. Store."}, At: sampleAt},
		domain.AskAnswered{AskID: question, Answers: []domain.AskPick{{Picked: []string{"Postgres"}}, {Other: "Redis"}}, Note: "We run it.", At: sampleAt},
		domain.AskAnswered{AskID: plan, Verdict: domain.AskSendBack, Note: "Split it.", At: sampleAt},
		domain.AskDismissed{AskID: plan, Note: "Not now.", At: sampleAt},
		domain.AskWithdrawn{AskID: question, RunID: run, Reason: "Found it.", At: sampleAt},
		domain.AskDelivered{AskID: question, RunID: run, Route: domain.AskRouteConversation, At: sampleAt},
		domain.AskOpened{AskID: question, Kind: domain.AskQuestion, PersonaID: "dinesh", RunID: run, AskedIn: domain.AskedInTask, Body: body, To: domain.RolePM, At: sampleAt},
		domain.AskDelivered{AskID: question, RunID: run, Route: domain.AskRouteColleague, Persona: "jared", At: sampleAt},
		domain.AskAnswered{AskID: question, Answers: []domain.AskPick{{Picked: []string{"SQLite"}}}, By: "jared", At: sampleAt},
	}
}

func shareSamples(run domain.RunID) []domain.Event {
	const share = domain.ShareID("00000000-0000-4000-9000-000000000003")
	files := []domain.SharedFile{
		{N: 1, Name: "shot <1>.png", Kind: domain.ShareKindImage, Media: "image/png", Size: 11, Hash: "ab"},
		{N: 2, Name: "t.csv", Kind: domain.ShareKindText, Media: "text/plain", Size: 4, Hash: "cd", Table: true},
		{N: 3, Name: "before.png", Kind: domain.ShareKindImage, Media: "image/png", Size: 11, Hash: "ef", Pair: 1, Side: domain.ShareSideBefore, Label: "Settings, dark"},
		{N: 4, Name: "after.png", Kind: domain.ShareKindImage, Media: "image/png", Size: 12, Hash: "01", Pair: 1, Side: domain.ShareSideAfter, Label: "Settings, dark"},
	}
	return []domain.Event{
		domain.ShareAdded{ShareID: share, PersonaID: "dinesh", RunID: run, TaskID: "task-1", Title: "Result", Note: "Look.", Files: files, At: sampleAt},
		domain.ShareAdded{ShareID: share, PersonaID: "erlich", RunID: run, Title: "Chat", Files: files[:1], At: sampleAt},
		domain.ShareRemoved{ShareID: share, At: sampleAt},
	}
}
