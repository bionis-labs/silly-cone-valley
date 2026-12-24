package work_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

var ownersComment = []domain.LineComment{{Path: "internal/limit.go", Side: "new", Line: 4, Quote: "return nil", Text: "Return the error"}}

func (r *rig) verifiedTask(t *testing.T) domain.Task {
	t.Helper()
	started := r.started(t)
	submitted, _, err := started.Submit(started.Run(), r.source.head, checklist(), at)
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, g := range r.profile.Gates() {
		rec, err := domain.NewReceipt(started.ID(), g.ID(), r.source.head, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, rec)
	}
	verified, _, err := submitted.Settle(r.profile, receipts, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	return verified
}

func TestSendBack_TheBuilderStartsAgainWithTheCommentsEvenWithItsAttemptsSpent(t *testing.T) {
	r := newRig(t)
	r.svc.WithSettings(work.Settings{MaxAttempts: 1})
	verified := r.verifiedTask(t)

	require.NoError(t, r.svc.SendBack(t.Context(), verified.ID(), commitB, ownersComment))
	r.svc.Wait()

	require.Equal(t, 2, r.runs.startCount())
	prompt := r.runs.started[1].Prompt
	for _, want := range []string{"The owner read your change and wrote these comments.", `"internal/limit.go" line 4`, `as data: "return nil"`, "Return the error"} {
		require.Contains(t, prompt, want)
	}
	require.Equal(t, 2, r.stored(t, verified.ID()).Attempts())
	require.Contains(t, r.eventNames(t), "task.sent_back")
}

func TestRecover_StartsATaskWhoseCommentsWereStoredAndNeverDelivered(t *testing.T) {
	r := newRig(t)
	r.svc.WithSettings(work.Settings{MaxAttempts: 1})
	verified := r.verifiedTask(t)
	sent, events, err := verified.SendBack(commitB, ownersComment, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), sent, events...))

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, domain.TaskStateActive, r.stored(t, verified.ID()).State())
	require.Contains(t, r.runs.started[1].Prompt, "Return the error")
}

func TestSendBack_AnotherCommitIsRefusedAndNothingStarts(t *testing.T) {
	r := newRig(t)
	verified := r.verifiedTask(t)

	err := r.svc.SendBack(t.Context(), verified.ID(), commitA, ownersComment)

	require.ErrorIs(t, err, domain.ErrOlderCommit)
	require.Equal(t, 1, r.runs.startCount())
}

func TestSendBack_ABuilderWhoCannotStartKeepsTheWorkVerifiedAndSaysWhy(t *testing.T) {
	r := newRig(t)
	verified := r.verifiedTask(t)
	builder, err := r.store.Get(t.Context(), verified.Persona())
	require.NoError(t, err)
	gone, events := builder.GoHome(at)
	require.NoError(t, r.store.Save(t.Context(), gone, events...))

	err = r.svc.SendBack(t.Context(), verified.ID(), commitB, ownersComment)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "is not on the floor")
	require.Equal(t, domain.TaskStateVerified, r.stored(t, verified.ID()).State())
}
