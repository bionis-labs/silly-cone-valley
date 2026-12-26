package run_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type answer struct {
	approval run.Approval
	err      error
}

func bashInput(command string) []byte {
	raw, _ := json.Marshal(map[string]string{"command": command})
	return raw
}

func (r *rig) ask(ctx context.Context, s *fakeSession, toolUseID string, tool string, input []byte) <-chan answer {
	out := make(chan answer, 1)
	go func() {
		a, err := s.spec.Controller.Approve(s.requestContext(ctx), run.ToolRequest{SessionID: s.id, ToolUseID: toolUseID, Tool: tool, Input: input})
		out <- answer{a, err}
	}()
	return out
}

func (r *rig) openCards(t *testing.T, id string, n int) run.RunView {
	t.Helper()
	return r.waitFor(t, id, func(v run.RunView) bool { return len(v.Approvals) == n })
}

func settled(t *testing.T, ch <-chan answer) run.Approval {
	t.Helper()
	select {
	case got := <-ch:
		require.NoError(t, got.err)
		return got.approval
	case <-time.After(5 * time.Second):
		t.Fatal("the approval never returned")
		return run.Approval{}
	}
}

func notYet(t *testing.T, ch <-chan answer) {
	t.Helper()
	select {
	case got := <-ch:
		t.Fatalf("the approval returned before anyone decided: %+v", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func eventsOf[T domain.Event](events []domain.Event) []T {
	var out []T
	for _, e := range events {
		if x, ok := e.(T); ok {
			out = append(out, x)
		}
	}
	return out
}

func TestApprove_AnAskOpensACardWithEverythingTheOwnerNeedsAndWaits(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	input := bashInput("rm -rf ../build")

	answer := r.ask(t.Context(), session, "toolu_1", "Bash", input)

	got := r.openCards(t, view.ID, 1)
	card := got.Approvals[0]
	require.True(t, got.Waiting)
	require.Equal(t, "Bash", card.Tool)
	require.Equal(t, "T2", card.Tier)
	require.Equal(t, string(input), card.Input)
	require.Len(t, card.Hash, 64)
	require.Equal(t, card.OpenedAt.Add(domain.ApprovalLifetime), card.ExpiresAt)
	notYet(t, answer)

	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))

	approval := settled(t, answer)
	require.True(t, approval.Allow)
	require.Equal(t, input, approval.UpdatedInput)
	require.False(t, r.view(t, view.ID).Waiting)
	require.Equal(t, 1, countNamed(r.names(t, view.ID), "approval.opened"))
	require.Equal(t, 1, countNamed(r.names(t, view.ID), "approval.decided"))
}

func TestApprove_ADenialCarriesTheOwnersNoteBackToTheAgent(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("git clean -fd"))
	card := r.openCards(t, view.ID, 1).Approvals[0]

	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "deny", Note: "keep the untracked files"}))

	approval := settled(t, answer)
	require.False(t, approval.Allow)
	require.Equal(t, "keep the untracked files", approval.Message)
}

func TestDecide_TheFirstDecisionWinsEvenWhenTwoArriveTogether(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	card := r.openCards(t, view.ID, 1).Approvals[0]
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, decision := range []string{"allow", "deny"} {
		wg.Go(func() { results[i] = r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: decision}) })
	}
	wg.Wait()

	succeeded := 0
	for _, err := range results {
		if err == nil {
			succeeded++
		} else {
			require.ErrorIs(t, err, domain.ErrConflict)
		}
	}
	require.Equal(t, 1, succeeded)
	settled(t, answer)
	require.Equal(t, 1, countNamed(r.names(t, view.ID), "approval.decided"))
	require.ErrorIs(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}), domain.ErrConflict)
}

func TestDecide_Refusals(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	card := r.openCards(t, view.ID, 1).Approvals[0]

	require.ErrorIs(t, r.svc.Decide(t.Context(), "nope", run.DecideInput{Decision: "allow"}), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "maybe"}), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.Decide(t.Context(), "00000000-0000-4000-8000-0000000000ff", run.DecideInput{Decision: "allow"}), domain.ErrNotFound)
	require.ErrorIs(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "deny", Note: string(make([]byte, 20000))}), domain.ErrInvalid)
	require.True(t, r.view(t, view.ID).Waiting)

	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
	settled(t, answer)
	require.ErrorIs(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}), domain.ErrConflict)
}

func TestApprove_TwoParallelToolCallsGiveTwoCardsAndTheRunWaitsForBoth(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	first := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf a"))
	r.openCards(t, view.ID, 1)
	second := r.ask(t.Context(), session, "toolu_2", "Bash", bashInput("rm -rf b"))
	cards := r.openCards(t, view.ID, 2).Approvals

	require.NoError(t, r.svc.Decide(t.Context(), cards[0].ID, run.DecideInput{Decision: "allow"}))
	settled(t, first)
	require.True(t, r.view(t, view.ID).Waiting)
	notYet(t, second)
	require.NoError(t, r.svc.Decide(t.Context(), cards[1].ID, run.DecideInput{Decision: "deny"}))

	require.False(t, settled(t, second).Allow)
	require.False(t, r.view(t, view.ID).Waiting)
}

func TestApprove_ACardExpiresAfterTwentyFourHours(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	card := r.openCards(t, view.ID, 1).Approvals[0]
	eventually.Until(t, func() bool { return r.env.timerCount() == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, domain.ApprovalLifetime, r.env.waits[0])

	r.env.fire(0)

	approval := settled(t, answer)
	require.False(t, approval.Allow)
	require.Contains(t, approval.Message, "expired")
	expired := eventsOf[domain.ApprovalExpired](r.history(t, view.ID))
	require.Len(t, expired, 1)
	require.Equal(t, domain.CloseExpired, expired[0].Reason)
	require.ErrorIs(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}), domain.ErrConflict)
}

func TestApprove_ARequestTheCLICancelsClosesItsCard(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	ctx, cancel := context.WithCancel(t.Context())
	answer := r.ask(ctx, session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	r.openCards(t, view.ID, 1)

	cancel()

	require.False(t, settled(t, answer).Allow)
	got := r.waitFor(t, view.ID, func(v run.RunView) bool { return len(v.Approvals) == 0 })
	require.False(t, got.Waiting)
	require.Equal(t, domain.CloseTurnEnded, eventsOf[domain.ApprovalExpired](r.history(t, view.ID))[0].Reason)
}

func TestApprove_EveryExitClosesTheCardAndDeniesTheWaitingCall(t *testing.T) {
	tests := map[string]struct {
		end    func(*testing.T, *rig, run.RunView, *fakeSession)
		reason domain.CloseReason
	}{
		"turn completed": {func(_ *testing.T, _ *rig, _ run.RunView, s *fakeSession) {
			s.emit(run.TurnCompleted{TerminalReason: "completed"})
		}, domain.CloseTurnEnded},
		"process exit": {func(_ *testing.T, _ *rig, _ run.RunView, s *fakeSession) { s.crash(137) }, domain.CloseProcessExited},
		"stop": {func(t *testing.T, r *rig, v run.RunView, _ *fakeSession) {
			require.NoError(t, r.svc.Stop(t.Context(), v.ID))
		}, domain.CloseStopped},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			view, session := r.goLive(t, "erlich")
			answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
			r.openCards(t, view.ID, 1)

			tt.end(t, r, view, session)

			require.False(t, settled(t, answer).Allow)
			eventually.Until(t, func() bool { return len(eventsOf[domain.ApprovalExpired](r.history(t, view.ID))) == 1 }, 5*time.Second, 5*time.Millisecond)
			require.Equal(t, tt.reason, eventsOf[domain.ApprovalExpired](r.history(t, view.ID))[0].Reason)
			require.Empty(t, r.view(t, view.ID).Approvals)
		})
	}
}

func TestApprove_APathThatCannotBeResolvedIsDeniedNotAsked(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	r.ws.resolveErr = errors.New("disk on fire")

	approval := settled(t, r.ask(t.Context(), session, "toolu_1", "Write", []byte(`{"file_path":"/etc/hosts","content":"x"}`)))

	require.False(t, approval.Allow)
	require.Zero(t, countNamed(r.names(t, view.ID), "approval.opened"))
}

func TestApprove_ACallOnARunThatIsNoLongerLiveIsRefused(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	session.crash(1)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	got := <-r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))

	require.NoError(t, got.err)
	require.False(t, got.approval.Allow)
}

type flakyRepository struct {
	run.Repository
	mu     sync.Mutex
	failOn string
}

func (r *flakyRepository) failing(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failOn = name
}

func (r *flakyRepository) SaveRun(ctx context.Context, run domain.Run, events ...domain.Event) error {
	r.mu.Lock()
	failOn := r.failOn
	r.mu.Unlock()
	for _, e := range events {
		if failOn != "" && e.EventName() == failOn {
			return errors.New("the disk is full")
		}
	}
	return r.Repository.SaveRun(ctx, run, events...)
}

func newFlakyRig(t *testing.T) (*rig, *flakyRepository) {
	t.Helper()
	r := newRig(t)
	repo := &flakyRepository{Repository: r.store}
	r.svc = run.New(repo, r.rt, r.ws, r.env).WithSettings(run.Settings{EngineRoot: "/data", Home: "/home/me", StopGrace: 2 * time.Second, StartGap: time.Nanosecond})
	return r, repo
}

func TestApprove_ACardThatCannotBeRecordedIsRefusedNotHeldInMemory(t *testing.T) {
	r, repo := newFlakyRig(t)
	view, session := r.goLive(t, "erlich")
	repo.failing("approval.opened")

	approval := settled(t, r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build")))

	require.False(t, approval.Allow)
	require.Empty(t, r.view(t, view.ID).Approvals)
	require.False(t, r.view(t, view.ID).Waiting)
}

func TestDecide_ADecisionThatCannotBeRecordedDoesNotAllowTheCall(t *testing.T) {
	r, repo := newFlakyRig(t)
	view, session := r.goLive(t, "erlich")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	card := r.openCards(t, view.ID, 1).Approvals[0]
	repo.failing("approval.decided")

	err := r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"})

	require.ErrorContains(t, err, "disk is full")
	notYet(t, answer)
	require.True(t, r.view(t, view.ID).Waiting)
	repo.failing("")
	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
	require.True(t, settled(t, answer).Allow)
}

func TestApprove_ARequestThatEndsWithTheSessionRecordsWhyTheSessionEnded(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	cli := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf a"))
	r.openCards(t, view.ID, 1)

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))

	require.False(t, settled(t, cli).Allow)
	expired := eventsOf[domain.ApprovalExpired](r.history(t, view.ID))
	require.Len(t, expired, 1)
	require.Equal(t, domain.CloseStopped, expired[0].Reason)
}

func TestApprove_ARequestThatBeatsTheInitEventWaitsForTheRunToGoLiveThenOpensACard(t *testing.T) {
	r := newRig(t)
	view, session := r.start(t, "erlich", "hello")

	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))

	notYet(t, answer)
	require.Empty(t, r.view(t, view.ID).Approvals)
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	got := r.openCards(t, view.ID, 1)
	require.Equal(t, "live", got.State)
	require.True(t, got.Waiting)
	notYet(t, answer)
	require.NoError(t, r.svc.Decide(t.Context(), got.Approvals[0].ID, run.DecideInput{Decision: "allow"}))
	require.True(t, settled(t, answer).Allow)
}

func TestApprove_ARequestThatNeverSawTheInitEventIsRefusedWhenTheRunStops(t *testing.T) {
	r := newRig(t)
	view, session := r.start(t, "erlich", "hello")
	answer := r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	notYet(t, answer)

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))

	require.False(t, settled(t, answer).Allow)
	require.Empty(t, eventsOf[domain.ApprovalOpened](r.history(t, view.ID)))
}

func TestApprove_AParkedRequestWhoseCallerGivesUpReturnsAtOnceAndNeverOpensACard(t *testing.T) {
	r := newRig(t)
	view, session := r.start(t, "erlich", "hello")
	ctx, cancel := context.WithCancel(t.Context())
	answer := r.ask(ctx, session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	notYet(t, answer)

	cancel()

	select {
	case got := <-answer:
		require.False(t, got.approval.Allow)
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled request kept waiting")
	}
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	require.Empty(t, eventsOf[domain.ApprovalOpened](r.history(t, view.ID)))
}
