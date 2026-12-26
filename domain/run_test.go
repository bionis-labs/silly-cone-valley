package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var (
	at     = time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	runUID = "6f1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

var prompt, _ = domain.ParsePrompt("hello")

func mustRun(t *testing.T) domain.Run {
	t.Helper()
	id, err := domain.ParseRunID(runUID)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/run-1")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	r, events := domain.StartRunInSession(id, "erlich", workspace, model, 0, false, "", false, at)
	require.Len(t, events, 1)
	return r
}

func step(t *testing.T, r domain.Run, events []domain.Event, err error) domain.Run {
	t.Helper()
	require.NoError(t, err)
	return r
}

func runIn(t *testing.T, state domain.RunState) domain.Run {
	t.Helper()
	r := mustRun(t)
	if state == domain.RunStateStarting {
		return r
	}
	r, ev, err := r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, at)
	r = step(t, r, ev, err)
	switch state {
	case domain.RunStateHibernated:
		r, ev, err = r.Drain(at)
	case domain.RunStateInterrupted:
		r, ev, err = r.Interrupted(domain.InterruptProcessExit, at)
	case domain.RunStateResuming:
		r, ev, err = r.Interrupted(domain.InterruptProcessExit, at)
		r = step(t, r, ev, err)
		r, ev, err = r.Resume()
	case domain.RunStateEnded:
		r, ev, err = r.Stop(domain.ProcessExit{}, at)
	}
	return step(t, r, ev, err)
}

var allStates = []domain.RunState{
	domain.RunStateStarting, domain.RunStateLive, domain.RunStateHibernated,
	domain.RunStateInterrupted, domain.RunStateResuming, domain.RunStateEnded,
}

type trigger struct {
	name  string
	apply func(domain.Run) (domain.Run, []domain.Event, error)
	moves map[domain.RunState]domain.RunState
}

func triggers() []trigger {
	live := map[domain.RunState]domain.RunState{domain.RunStateLive: domain.RunStateLive}
	interrupt := func(reason domain.InterruptReason) func(domain.Run) (domain.Run, []domain.Event, error) {
		return func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Interrupted(reason, at) }
	}
	return []trigger{
		{"init validated", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.InitValidated(domain.RuntimeInit{}, at)
		},
			map[domain.RunState]domain.RunState{domain.RunStateStarting: domain.RunStateLive, domain.RunStateResuming: domain.RunStateLive}},
		{"start failed", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.StartFailed(domain.ProcessExit{}, at) },
			map[domain.RunState]domain.RunState{domain.RunStateStarting: domain.RunStateEnded}},
		{"engine restart", interrupt(domain.InterruptEngineRestart), map[domain.RunState]domain.RunState{
			domain.RunStateStarting: domain.RunStateInterrupted, domain.RunStateLive: domain.RunStateInterrupted, domain.RunStateResuming: domain.RunStateInterrupted}},
		{"process exit", interrupt(domain.InterruptProcessExit), map[domain.RunState]domain.RunState{domain.RunStateLive: domain.RunStateInterrupted}},
		{"escalated interrupt", interrupt(domain.InterruptEscalated), map[domain.RunState]domain.RunState{domain.RunStateLive: domain.RunStateInterrupted}},
		{"resume failed", interrupt(domain.InterruptResumeFailed), map[domain.RunState]domain.RunState{domain.RunStateResuming: domain.RunStateInterrupted}},
		{"drain", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Drain(at) },
			map[domain.RunState]domain.RunState{domain.RunStateLive: domain.RunStateHibernated}},
		{"resume", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Resume() }, map[domain.RunState]domain.RunState{
			domain.RunStateHibernated: domain.RunStateResuming, domain.RunStateInterrupted: domain.RunStateResuming}},
		{"stop", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Stop(domain.ProcessExit{}, at) }, map[domain.RunState]domain.RunState{
			domain.RunStateStarting: domain.RunStateEnded, domain.RunStateLive: domain.RunStateEnded, domain.RunStateHibernated: domain.RunStateEnded,
			domain.RunStateInterrupted: domain.RunStateEnded, domain.RunStateResuming: domain.RunStateEnded}},
		{"replace", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Replace(at) }, map[domain.RunState]domain.RunState{
			domain.RunStateHibernated: domain.RunStateEnded, domain.RunStateInterrupted: domain.RunStateEnded}},
		{"auth failed", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.AuthFailed(domain.ProcessExit{}, at) }, map[domain.RunState]domain.RunState{
			domain.RunStateStarting: domain.RunStateEnded, domain.RunStateLive: domain.RunStateEnded, domain.RunStateResuming: domain.RunStateEnded}},
		{"owner said", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.OwnerSaid(prompt, at) }, map[domain.RunState]domain.RunState{
			domain.RunStateStarting: domain.RunStateStarting, domain.RunStateLive: domain.RunStateLive}},
		{"turn started", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.TurnStarted() }, live},
		{"turn completed", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.TurnCompleted(domain.TurnResult{}, at)
		}, live},
		{"turn interrupted", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.TurnInterrupted(false, at) }, live},
		{"approval opened", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.OpenApproval(request("a"), at) }, live},
	}
}

func TestRun_TransitionTable(t *testing.T) {
	for _, tr := range triggers() {
		for _, from := range allStates {
			t.Run(tr.name+" from "+string(from), func(t *testing.T) {
				run, _, err := tr.apply(runIn(t, from))

				want, allowed := tr.moves[from]
				if !allowed {
					require.ErrorIs(t, err, domain.ErrConflict)
					require.Equal(t, from, run.State())
					return
				}
				require.NoError(t, err)
				require.Equal(t, want, run.State())
			})
		}
	}
}

func request(id string) domain.ApprovalRequest {
	approvalID := map[string]string{
		"a": "11111111-1111-4111-8111-111111111111", "b": "22222222-2222-4222-8222-222222222222",
	}[id]
	return domain.ApprovalRequest{ID: domain.ApprovalID(approvalID), ToolUseID: "toolu_" + id, Tool: "Bash", Input: []byte(`{"command":"rm -rf build"}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}
}

func names(events []domain.Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.EventName()
	}
	return out
}

func TestRun_StartingRecordsWhoRunsWhereAndHowConfined(t *testing.T) {
	id, _ := domain.ParseRunID(runUID)
	workspace, _ := domain.ParseWorkspace("/data/ws/run-1")
	model, _ := domain.ParseModel("haiku")

	r, events := domain.StartRunInSession(id, "gilfoyle", workspace, model, 0, true, "", false, at)

	require.Equal(t, domain.RunStateStarting, r.State())
	require.Equal(t, "gilfoyle", r.PersonaID().String())
	require.True(t, r.Confined())
	require.Equal(t, []domain.Event{domain.RunStarted{RunID: id, PersonaID: "gilfoyle", Workspace: "/data/ws/run-1", Model: "haiku", Confined: true, At: at}}, events)
}

func TestRun_InitValidatedGoesLiveAndAResumeIsRecordedAsResumed(t *testing.T) {
	r := mustRun(t)
	live, events, err := r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332", Tools: []string{"Bash"}, PermissionMode: "default"}, at)
	require.NoError(t, err)
	require.Equal(t, []string{"run.init.validated"}, names(events))

	interrupted, _, err := live.Interrupted(domain.InterruptEngineRestart, at)
	require.NoError(t, err)
	resuming, _, err := interrupted.Resume()
	require.NoError(t, err)
	_, events, err = resuming.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.333"}, at)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.RunResumed{RunID: r.ID(), CLIVersion: "2.1.333", At: at}}, events)
}

func TestRun_TheRuntimesNoteOnItsSetupIsKeptOnTheStartAndOnTheResume(t *testing.T) {
	r := mustRun(t)
	init := domain.RuntimeInit{CLIVersion: "2.1.335", PermissionMode: "default", Note: "not in auto mode"}

	live, events, err := r.InitValidated(init, at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.RunInitValidated{RunID: r.ID(), CLIVersion: "2.1.335", PermissionMode: "default", Note: "not in auto mode", At: at}}, events)

	interrupted, _, err := live.Interrupted(domain.InterruptEngineRestart, at)
	require.NoError(t, err)
	resuming, _, err := interrupted.Resume()
	require.NoError(t, err)
	_, events, err = resuming.InitValidated(init, at)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.RunResumed{RunID: r.ID(), CLIVersion: "2.1.335", Note: "not in auto mode", At: at}}, events)
}

func TestRun_AnApprovalOpenedFromAnyStateSurvivesASnapshotOrIsRefused(t *testing.T) {
	for _, state := range allStates {
		t.Run(string(state), func(t *testing.T) {
			opened, _, err := runIn(t, state).OpenApproval(request("a"), at)
			if state != domain.RunStateLive {
				require.ErrorIs(t, err, domain.ErrConflict)
				return
			}
			require.NoError(t, err)

			restored, err := domain.RestoreRun(opened.Snapshot())

			require.NoError(t, err)
			require.Equal(t, opened, restored)
		})
	}
}

func TestRun_MethodsNeverMutateTheReceiver(t *testing.T) {
	r := runIn(t, domain.RunStateLive)

	_, _, err := r.Stop(domain.ProcessExit{}, at)
	require.NoError(t, err)
	_, _, err = r.OpenApproval(request("a"), at)
	require.NoError(t, err)

	require.Equal(t, domain.RunStateLive, r.State())
	require.Empty(t, r.Approvals())
}

func TestRun_TurnsAreCountedAndTheTurnFlagFollowsThem(t *testing.T) {
	r := runIn(t, domain.RunStateLive)

	r, _, err := r.TurnStarted()
	require.NoError(t, err)
	require.True(t, r.TurnRunning())
	r, events, err := r.TurnCompleted(domain.TurnResult{TerminalReason: "completed", Usage: domain.TokenUsage{Input: 3, Output: 5}}, at)

	require.NoError(t, err)
	require.False(t, r.TurnRunning())
	require.Equal(t, 1, r.Turns())
	require.Equal(t, []domain.Event{domain.RunTurnCompleted{RunID: r.ID(), TerminalReason: "completed", Turns: 1, Usage: domain.TokenUsage{Input: 3, Output: 5}, At: at}}, events)
}

func TestRun_AnOwnerInterruptRecordsAFactAndLeavesTheRunLive(t *testing.T) {
	r := runIn(t, domain.RunStateLive)

	after, events, err := r.TurnInterrupted(true, at)

	require.NoError(t, err)
	require.Equal(t, domain.RunStateLive, after.State())
	require.Equal(t, []domain.Event{domain.RunTurnInterrupted{RunID: r.ID(), Escalated: true, At: at}}, events)
}

func TestRun_EndingRecordsHowAndHowCleanly(t *testing.T) {
	tests := []struct {
		name string
		end  func(domain.Run) (domain.Run, []domain.Event, error)
		want domain.Outcome
	}{
		{"stop", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.Stop(domain.ProcessExit{Code: 0, Swept: 2}, at)
		}, domain.OutcomeStopped},
		{"auth failed", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.AuthFailed(domain.ProcessExit{Code: 1, Swept: 2}, at)
		}, domain.OutcomeAuthFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, events, err := tt.end(runIn(t, domain.RunStateLive))

			require.NoError(t, err)
			require.Equal(t, tt.want, r.EndedAs())
			ended := events[len(events)-1].(domain.RunEnded)
			require.Equal(t, 2, ended.Swept)
			require.Equal(t, tt.want, ended.Outcome)
		})
	}
}

func TestRun_AParkedRunReplacedByANewerOneEndsAsReplacedAndSaysSo(t *testing.T) {
	for _, parked := range []domain.RunState{domain.RunStateHibernated, domain.RunStateInterrupted} {
		t.Run(string(parked), func(t *testing.T) {
			next, events, err := runIn(t, parked).Replace(at.Add(time.Hour))

			require.NoError(t, err)
			require.Equal(t, domain.RunStateEnded, next.State())
			require.Equal(t, domain.OutcomeReplaced, next.EndedAs())
			require.Equal(t, []string{"run.ended"}, names(events))
			ended := events[0].(domain.RunEnded)
			require.Equal(t, domain.OutcomeReplaced, ended.Outcome)
			require.Equal(t, at.Add(time.Hour), ended.At)
			require.Empty(t, next.OpenApprovals())
		})
	}
}

func TestRun_AnApprovalIsDecidedOnceAndTheFirstDecisionWins(t *testing.T) {
	r, events, err := runIn(t, domain.RunStateLive).OpenApproval(request("a"), at)
	require.NoError(t, err)
	require.Equal(t, []string{"approval.opened"}, names(events))
	require.True(t, r.Waiting())
	id := r.OpenApprovals()[0].ID()

	decided, events, err := r.DecideApproval(id, domain.ApprovalAllowed, "  go ahead ", at.Add(time.Minute))

	require.NoError(t, err)
	require.False(t, decided.Waiting())
	require.Equal(t, []domain.Event{domain.ApprovalDecided{RunID: r.ID(), ApprovalID: id, ToolUseID: "toolu_a", Decision: domain.ApprovalAllowed, Note: "go ahead", At: at.Add(time.Minute)}}, events)
	_, _, err = decided.DecideApproval(id, domain.ApprovalDenied, "", at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = decided.ExpireApproval(id, domain.CloseExpired, at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRun_DecidingAnUnknownApprovalIsNotFound(t *testing.T) {
	_, _, err := runIn(t, domain.RunStateLive).DecideApproval("33333333-3333-4333-8333-333333333333", domain.ApprovalAllowed, "", at)

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRun_ANoteHasALimit(t *testing.T) {
	r, _, err := runIn(t, domain.RunStateLive).OpenApproval(request("a"), at)
	require.NoError(t, err)

	_, _, err = r.DecideApproval(r.OpenApprovals()[0].ID(), domain.ApprovalDenied, strings.Repeat("é", 10001), at)

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRun_TwoParallelToolCallsGiveTwoCardsAndTheRunWaitsForBoth(t *testing.T) {
	r := runIn(t, domain.RunStateLive)
	r, _, err := r.OpenApproval(request("a"), at)
	require.NoError(t, err)
	r, _, err = r.OpenApproval(request("b"), at)
	require.NoError(t, err)

	r, _, err = r.DecideApproval(request("a").ID, domain.ApprovalAllowed, "", at)
	require.NoError(t, err)
	require.True(t, r.Waiting())
	r, _, err = r.DecideApproval(request("b").ID, domain.ApprovalDenied, "", at)

	require.NoError(t, err)
	require.False(t, r.Waiting())
	require.Len(t, r.Approvals(), 2)
}

func TestRun_ACardIsOpenedOncePerToolCall(t *testing.T) {
	r, _, err := runIn(t, domain.RunStateLive).OpenApproval(request("a"), at)
	require.NoError(t, err)

	_, _, err = r.OpenApproval(request("a"), at)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestRun_OnlyACallThatAsksTheOwnerOpensACard(t *testing.T) {
	r := runIn(t, domain.RunStateLive)
	for _, tier := range []domain.Tier{domain.TierT0, domain.TierT4} {
		req := request("a")
		req.Tier = tier

		_, _, err := r.OpenApproval(req, at)

		require.ErrorIs(t, err, domain.ErrInvalid, tier)
	}
}

func TestRun_EveryExitClosesTheOpenCardsExactlyOnceWithItsReason(t *testing.T) {
	tests := []struct {
		name   string
		exit   func(domain.Run) (domain.Run, []domain.Event, error)
		reason domain.CloseReason
	}{
		{"stop", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Stop(domain.ProcessExit{}, at) }, domain.CloseStopped},
		{"drain", func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Drain(at) }, domain.CloseDrained},
		{"turn completed", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.TurnCompleted(domain.TurnResult{}, at)
		}, domain.CloseTurnEnded},
		{"process exit", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.Interrupted(domain.InterruptProcessExit, at)
		}, domain.CloseProcessExited},
		{"engine restart", func(r domain.Run) (domain.Run, []domain.Event, error) {
			return r.Interrupted(domain.InterruptEngineRestart, at)
		}, domain.CloseEngineRestart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := runIn(t, domain.RunStateLive)
			r, _, err := r.OpenApproval(request("a"), at)
			require.NoError(t, err)
			r, _, err = r.OpenApproval(request("b"), at)
			require.NoError(t, err)

			after, events, err := tt.exit(r)

			require.NoError(t, err)
			require.Empty(t, after.OpenApprovals())
			expired := 0
			for _, e := range events {
				if x, ok := e.(domain.ApprovalExpired); ok {
					expired++
					require.Equal(t, tt.reason, x.Reason)
				}
			}
			require.Equal(t, 2, expired)
		})
	}
}

func TestRun_AClosedCardKeepsItsHashButNotItsInput(t *testing.T) {
	r, _, err := runIn(t, domain.RunStateLive).OpenApproval(request("a"), at)
	require.NoError(t, err)
	open := r.OpenApprovals()[0]
	require.Equal(t, `{"command":"rm -rf build"}`, string(open.Input()))
	require.Equal(t, at.Add(domain.ApprovalLifetime), open.ExpiresAt())

	closed, _, err := r.ExpireApproval(open.ID(), domain.CloseExpired, at.Add(domain.ApprovalLifetime))

	require.NoError(t, err)
	approval := closed.Approvals()[0]
	require.Equal(t, domain.ApprovalStateExpired, approval.State())
	require.Equal(t, open.Hash(), approval.Hash())
	require.Empty(t, approval.Input())
}

func TestRun_TheOpenedEventClipsTheInputAndKeepsTheHashOfTheWholeOfIt(t *testing.T) {
	req := request("a")
	req.Input = []byte(`{"command":"` + strings.Repeat("x", 5000) + `"}`)

	r, events, err := runIn(t, domain.RunStateLive).OpenApproval(req, at)

	require.NoError(t, err)
	opened := events[0].(domain.ApprovalOpened)
	require.LessOrEqual(t, len(opened.Input), 2048+len("…"))
	require.Equal(t, r.OpenApprovals()[0].Hash(), opened.Hash)
	require.Len(t, opened.Hash, 64)
}

func TestRun_TheApprovalInputCannotBeChangedFromOutside(t *testing.T) {
	req := request("a")
	r, _, err := runIn(t, domain.RunStateLive).OpenApproval(req, at)
	require.NoError(t, err)

	req.Input[0] = 'X'
	r.OpenApprovals()[0].Input()[0] = 'Y'

	require.Equal(t, `{"command":"rm -rf build"}`, string(r.OpenApprovals()[0].Input()))
}

func TestRun_FactsThatChangeNothingStillCarryTheRunAndClipLongText(t *testing.T) {
	r := runIn(t, domain.RunStateLive)

	said := r.Said(domain.RoleAssistant, strings.Repeat("a", 400000), at)
	whole := r.Said(domain.RoleAssistant, strings.Repeat("a", 5000), at)
	requested := r.ToolWasRequested("toolu_1", "Bash", []byte(`{"command":"ls"}`), domain.PolicyDecision{Verdict: domain.VerdictAllow, Tier: domain.TierT0}, at)
	unknown := r.RuntimeSaidSomethingUnknown([]byte(strings.Repeat("z", 5000)), at)

	require.Equal(t, r.ID(), said.RunID)
	require.LessOrEqual(t, len(said.Text), 256<<10+len("…"))
	require.Len(t, whole.Text, 5000, "a long answer is kept whole, not cut at a few thousand characters")
	require.Equal(t, domain.VerdictAllow, requested.Verdict)
	require.Len(t, requested.InputHash, 64)
	require.LessOrEqual(t, len(unknown.Raw), 2048+len("…"))
}

func TestEventNamesAreStable(t *testing.T) {
	want := []struct {
		event domain.Event
		name  string
	}{
		{domain.RunStarted{}, "run.started"}, {domain.RunInitValidated{}, "run.init.validated"}, {domain.RunMessage{}, "run.message"},
		{domain.RunTurnCompleted{}, "run.turn.completed"}, {domain.RunTurnInterrupted{}, "run.turn.interrupted"}, {domain.RunInterrupted{}, "run.interrupted"},
		{domain.RunHibernated{}, "run.hibernated"}, {domain.RunResumed{}, "run.resumed"}, {domain.RunEnded{}, "run.ended"},
		{domain.ToolRequested{}, "tool.requested"}, {domain.ToolCompleted{}, "tool.completed"}, {domain.ApprovalOpened{}, "approval.opened"},
		{domain.ApprovalDecided{}, "approval.decided"}, {domain.ApprovalExpired{}, "approval.expired"}, {domain.RuntimeUnknownEvent{}, "runtime.unknown_event"},
	}
	for _, tt := range want {
		require.Equal(t, tt.name, tt.event.EventName())
	}
}

func TestParseRunValueObjects(t *testing.T) {
	_, err := domain.ParseRunID("not-a-uuid")
	require.ErrorIs(t, err, domain.ErrInvalid)
	id, err := domain.ParseRunID(strings.ToUpper(runUID))
	require.NoError(t, err)
	require.Equal(t, runUID, id.String())

	for _, bad := range []string{"", "relative/path", "/data/../etc", "/data/ws/"} {
		_, err := domain.ParseWorkspace(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	for _, bad := range []string{"", "two words", "tab\tx", strings.Repeat("m", 65)} {
		_, err := domain.ParseModel(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("é", 200001), "nul\x00byte"} {
		_, err := domain.ParsePrompt(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	said, err := domain.ParsePrompt("  fix the build \n")
	require.NoError(t, err)
	require.Equal(t, "fix the build", said.String())
	_, err = domain.ParseApprovalID("nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.ParseTier("T9")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.ParseApprovalDecision("maybe")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestStartRunInSession_ARunKnowsItsSessionAndWhetherItOpenedIt(t *testing.T) {
	id, err := domain.ParseRunID(runUID)
	require.NoError(t, err)
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/run-1")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)

	legacy, _ := domain.StartRunInSession(id, "erlich", workspace, model, 0, false, "", false, at)
	require.Equal(t, domain.SessionID(id), legacy.Session(), "a run without a persona session is its own session")
	require.True(t, legacy.OpensSession())

	opening, events := domain.StartRunInSession(id, "erlich", workspace, model, 0, false, session, false, at)
	require.Equal(t, session, opening.Session())
	require.True(t, opening.OpensSession())
	require.Equal(t, session.String(), events[0].(domain.RunStarted).Session)

	later, laterEvents := domain.StartRunInSession(id, "erlich", workspace, model, 0, false, session, true, at)
	require.False(t, later.OpensSession())
	require.True(t, laterEvents[0].(domain.RunStarted).ResumesSession)

	restored, err := domain.RestoreRun(later.Snapshot())
	require.NoError(t, err)
	require.Equal(t, later, restored)
}

func TestRun_OnlyARunThatNeitherResumesNorIsDetachedOpensAPersonasConversation(t *testing.T) {
	id, err := domain.ParseRunID(runUID)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/run-1")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	session := domain.SessionID("33333333-3333-4333-8333-333333333333")

	plain, _ := domain.StartRunInSession(id, "erlich", workspace, model, 0, false, session, false, at)
	resuming, _ := domain.StartRunInSession(id, "erlich", workspace, model, 0, false, session, true, at)
	detached, _ := domain.StartDetachedRunInSession(id, "erlich", workspace, model, 0, false, session, at)
	restored, err := domain.RestoreRun(detached.Snapshot())
	require.NoError(t, err)

	require.True(t, plain.OpensConversation())
	require.False(t, resuming.OpensConversation())
	require.False(t, detached.OpensConversation())
	require.True(t, detached.OpensSession(), "it still opens a CLI session of its own")
	require.False(t, restored.OpensConversation(), "and a restart does not change that")
}

func TestStartRunInSession_ARunKeepsTheCompactionWindowItStartedWithAcrossARestore(t *testing.T) {
	id, err := domain.ParseRunID(runUID)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/run-1")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)

	started, events := domain.StartRunInSession(id, "erlich", workspace, model, 200000, false, "", false, at)

	require.Equal(t, 200000, started.Window())
	require.Equal(t, 200000, events[0].(domain.RunStarted).Window)
	restored, err := domain.RestoreRun(started.Snapshot())
	require.NoError(t, err)
	require.Equal(t, 200000, restored.Window())
	negative := started.Snapshot()
	negative.Window = -1
	_, err = domain.RestoreRun(negative)
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRun_TheStartAndTheEndAreKeptThroughASnapshot(t *testing.T) {
	r := mustRun(t)
	require.Equal(t, at, r.StartedAt())
	require.True(t, r.EndedAt().IsZero())

	later := at.Add(time.Hour)
	ended, _, err := r.Stop(domain.ProcessExit{}, later)
	require.NoError(t, err)
	require.Equal(t, later, ended.EndedAt())

	restored, err := domain.RestoreRun(ended.Snapshot())
	require.NoError(t, err)
	require.Equal(t, at, restored.StartedAt())
	require.Equal(t, later, restored.EndedAt())
}
