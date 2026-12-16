package contract

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func runsReads(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"the live runs are the ones that have not ended, in start order, with their approvals": liveRunsListed,
		"a run that ended with nothing open leaves the live runs but not the full list":        endedLeavesLive,
		"runs are paged newest first and the cursor continues where the page stopped":          runsPaged,
		"the run holding an approval is found by the approval's id, open or closed":            runOfApproval,
		"the runs touched after a sequence are the ones with a later event, each once":         runsTouched,
		"the runs of a workspace come back in start order with the allows kept on their cards": runsInWorkspace,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func runFor(t *testing.T, id string, persona domain.PersonaID) domain.Run {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/" + id)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	r, _ := domain.StartRunInSession(runID, persona, workspace, model, 0, false, "", false, at)
	return r
}

func runID(n int) string {
	return fmt.Sprintf("%08x-aaaa-4aaa-8aaa-aaaaaaaaaaaa", n)
}

func endedRunFor(t *testing.T, n int, persona domain.PersonaID) domain.Run {
	t.Helper()
	r := runFor(t, runID(n), persona)
	r, _, err := r.Stop(domain.ProcessExit{}, at)
	require.NoError(t, err)
	return r
}

func liveRunsListed(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	require.NoError(t, s.SaveRun(t.Context(), endedRunFor(t, 1, "erlich")))
	waiting, events := busy(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	require.NoError(t, s.SaveRun(t.Context(), waiting, events...))
	starting := runFor(t, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "dinesh")
	require.NoError(t, s.SaveRun(t.Context(), starting))
	require.NoError(t, s.SaveRun(t.Context(), endedRunFor(t, 2, "dinesh")))

	snap, err := s.LiveRuns(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.Run{waiting, starting}, snap.Runs)
	require.Len(t, snap.Runs[0].OpenApprovals(), 1)
}

func endedLeavesLive(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, events := busy(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, s.SaveRun(t.Context(), r, events...))
	r, more, err := r.Stop(domain.ProcessExit{}, at)
	require.NoError(t, err)
	require.NoError(t, s.SaveRun(t.Context(), r, more...))

	live, err := s.LiveRuns(t.Context())
	full, fullErr := s.Runs(t.Context())

	require.NoError(t, err)
	require.NoError(t, fullErr)
	require.Empty(t, live.Runs)
	require.Equal(t, []domain.Run{r}, full.Runs)
	require.Equal(t, full.AsOf, live.AsOf)
}

func runsPaged(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	var all []domain.Run
	for n := 1; n <= 5; n++ {
		r := endedRunFor(t, n, "erlich")
		all = append(all, r)
		require.NoError(t, s.SaveRun(t.Context(), r))
	}
	elsewhere := endedRunFor(t, 6, "dinesh")
	require.NoError(t, s.SaveRun(t.Context(), elsewhere))

	mine, err := s.RunsBefore(t.Context(), "erlich", 0, 2)
	require.NoError(t, err)
	mineMore, err := s.RunsBefore(t.Context(), "erlich", mine.Next, 4)
	require.NoError(t, err)
	theirs, err := s.RunsBefore(t.Context(), "dinesh", 0, 3)
	require.NoError(t, err)
	first, err := s.RunsBefore(t.Context(), "", 0, 2)
	require.NoError(t, err)
	second, err := s.RunsBefore(t.Context(), "", first.Next, 2)
	require.NoError(t, err)
	last, err := s.RunsBefore(t.Context(), "", second.Next, 2)
	require.NoError(t, err)
	exact, err := s.RunsBefore(t.Context(), "", 0, 6)
	require.NoError(t, err)
	nothing, err := s.RunsBefore(t.Context(), "", 0, 0)
	require.NoError(t, err)

	require.Equal(t, []domain.Run{all[4], all[3]}, mine.Runs)
	require.NotZero(t, mine.Next)
	require.Equal(t, []domain.Run{all[2], all[1], all[0]}, mineMore.Runs)
	require.Zero(t, mineMore.Next)
	require.Equal(t, []domain.Run{elsewhere}, theirs.Runs)
	require.Zero(t, theirs.Next)
	require.Equal(t, []domain.Run{elsewhere, all[4]}, first.Runs)
	require.NotZero(t, first.Next)
	require.Equal(t, []domain.Run{all[3], all[2]}, second.Runs)
	require.NotZero(t, second.Next)
	require.Equal(t, []domain.Run{all[1], all[0]}, last.Runs)
	require.Zero(t, last.Next)
	require.Len(t, exact.Runs, 6)
	require.Zero(t, exact.Next)
	require.Empty(t, nothing.Runs)
}

func runOfApproval(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	require.NoError(t, s.SaveRun(t.Context(), endedRunFor(t, 1, "erlich")))
	r, events := busy(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	require.NoError(t, s.SaveRun(t.Context(), r, events...))

	open, err := s.RunOfApproval(t.Context(), "22222222-2222-4222-8222-222222222222")
	decided, decidedErr := s.RunOfApproval(t.Context(), "11111111-1111-4111-8111-111111111111")
	_, unknownErr := s.RunOfApproval(t.Context(), "33333333-3333-4333-8333-333333333333")

	require.NoError(t, err)
	require.NoError(t, decidedErr)
	require.Equal(t, r, open)
	require.Equal(t, r, decided)
	require.ErrorIs(t, unknownErr, domain.ErrNotFound)
}

func runsInWorkspace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	workspace, err := domain.ParseWorkspace("/repo/.scv/worktrees/t1")
	require.NoError(t, err)
	other, err := domain.ParseWorkspace("/repo/.scv/worktrees/t2")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	inWorkspace := func(n int, command string, keep domain.ApprovalKeep) domain.Run {
		runID, err := domain.ParseRunID(runID(n))
		require.NoError(t, err)
		r, _ := domain.StartRunInSession(runID, "dinesh", workspace, model, 0, false, "", false, at)
		r, _, err = r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.335", Tools: []string{"Bash"}, PermissionMode: "default"}, at)
		require.NoError(t, err)
		card := fmt.Sprintf("%08x-bbbb-4bbb-8bbb-bbbbbbbbbbbb", n)
		r, _, err = r.OpenApproval(domain.ApprovalRequest{
			ID: domain.ApprovalID(card), ToolUseID: "toolu_" + card, Tool: "Bash", Input: []byte(`{"command":"` + command + `"}`), Tier: domain.TierT2,
			Cause: domain.CauseRuntimeAsk, Rules: []string{"Bash(" + command + ")"}, Keeps: []domain.ApprovalKeep{domain.KeepTask, domain.KeepAlways},
		}, at)
		require.NoError(t, err)
		r, _, err = r.DecideKeeping(domain.ApprovalID(card), domain.ApprovalAllowed, keep, "", at)
		require.NoError(t, err)
		return r
	}
	first := inWorkspace(1, "touch a.txt", domain.KeepTask)
	second := inWorkspace(2, "touch b.txt", domain.KeepAlways)
	for _, r := range []domain.Run{first, endedRunFor(t, 3, "dinesh"), second} {
		require.NoError(t, s.SaveRun(t.Context(), r))
	}

	runs, err := s.RunsIn(t.Context(), workspace)
	none, noneErr := s.RunsIn(t.Context(), other)

	require.NoError(t, err)
	require.Equal(t, []domain.Run{first, second}, runs)
	var approvals []domain.Approval
	for _, r := range runs {
		approvals = append(approvals, r.Approvals()...)
	}
	require.Equal(t, []string{"Bash(touch a.txt)"}, domain.KeptRules(approvals, domain.KeepTask))
	require.Equal(t, []string{"Bash(touch b.txt)"}, domain.KeptRules(approvals, domain.KeepAlways))
	require.NoError(t, noneErr)
	require.Empty(t, none)
}

func runsTouched(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, events := busy(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, s.SaveRun(t.Context(), first, events...))
	all, err := s.RunsTouchedAfter(t.Context(), 0)
	require.NoError(t, err)
	require.Equal(t, []domain.RunID{first.ID()}, all.Runs, "a run with many events is listed once")
	require.Positive(t, all.AsOf)

	second := endedRunFor(t, 7, "dinesh")
	r, secondEvents := liveRun(t, second.ID().String())
	require.NoError(t, s.SaveRun(t.Context(), r, secondEvents...))
	later, err := s.RunsTouchedAfter(t.Context(), all.AsOf)
	require.NoError(t, err)
	require.Equal(t, []domain.RunID{second.ID()}, later.Runs)
	require.Greater(t, later.AsOf, all.AsOf)

	quiet, err := s.RunsTouchedAfter(t.Context(), later.AsOf)
	require.NoError(t, err)
	require.Empty(t, quiet.Runs)
	require.Equal(t, later.AsOf, quiet.AsOf)

	stopped, stopEvents, err := first.Stop(domain.ProcessExit{}, at)
	require.NoError(t, err)
	require.NoError(t, s.SaveRun(t.Context(), stopped, stopEvents...))
	again, err := s.RunsTouchedAfter(t.Context(), later.AsOf)
	require.NoError(t, err)
	require.Equal(t, []domain.RunID{first.ID()}, again.Runs)
}
