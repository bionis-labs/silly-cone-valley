package confirmations_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	memorydriver "github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/confirmations"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
)

var noon = time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

type env struct {
	mu sync.Mutex
	n  int
}

func (*env) Now() time.Time { return noon }

func (e *env) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

func (*env) After(time.Duration) <-chan time.Time { return make(chan time.Time) }

type cards struct {
	mu   sync.Mutex
	open map[domain.ApprovalID]bool
}

func (c *cards) CardOpen(_ context.Context, id domain.ApprovalID) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.open[id], nil
}

func (c *cards) close(id domain.ApprovalID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.open[id] = false
}

type rig struct {
	store *memorydriver.Store
	guard *idempotency.Guard
	cards *cards
	svc   *confirmations.Service
	runs  atomic.Int64
}

func newRig(t *testing.T) *rig {
	t.Helper()
	store := memorydriver.NewStore()
	r := &rig{store: store, guard: idempotency.New(store), cards: &cards{open: map[domain.ApprovalID]bool{"card-1": true}}}
	r.svc = confirmations.New(store, r.guard, r.cards, &env{})
	return r
}

func request(key, goal string) domain.ConfirmationRequest {
	payload := fmt.Sprintf(`{"goal_id":%q}`, goal)
	return domain.ConfirmationRequest{Key: key, Command: "goal.ship", Payload: payload, Digest: domain.DigestOf([]byte(payload)), Text: "Push the goal " + goal + "."}
}

func (r *rig) pushes(body string, err error) confirmations.Runner {
	return func(ctx context.Context, c domain.Confirmation) ([]byte, error) {
		out, _, ranErr := r.guard.Once(ctx, c.Key, c.Digest, func(context.Context) ([]byte, error) {
			r.runs.Add(1)
			return []byte(body), err
		})
		return out, ranErr
	}
}

func (r *rig) park(t *testing.T, req domain.ConfirmationRequest) domain.Confirmation {
	t.Helper()
	c, err := r.svc.Park(t.Context(), req)
	require.NoError(t, err)
	return c
}

func TestPark_TheSameRequestIsOneCardWhateverTheKeyAndAnotherRequestUnderTheKeyIsRefused(t *testing.T) {
	r := newRig(t)
	first := r.park(t, request("k1", "g1"))

	again := r.park(t, request("k1", "g1"))
	otherKey := r.park(t, request("k2", "g1"))
	_, reused := r.svc.Park(t.Context(), request("k1", "g2"))

	require.Equal(t, domain.ConfirmationOpen, first.State)
	require.Equal(t, first.ID, again.ID)
	require.Equal(t, first.ID, otherKey.ID)
	require.ErrorIs(t, reused, idempotency.ErrKeyReused)
	entries, err := r.store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestHeld_ASecondKeyMergedIntoAnOpenCardGetsItsRecordedResultOnceItRanAndNothingElse(t *testing.T) {
	r := newRig(t)
	req := request("k1", "g1")
	c := r.park(t, req)
	require.Equal(t, c.ID, r.park(t, request("k2", "g1")).ID)
	_, _, err := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes(`{"result":"pushed"}`, nil))
	require.NoError(t, err)

	held, body, found, err := r.svc.Held(t.Context(), "k2", req.Command, req.Digest)

	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, c.ID, held.ID)
	require.Equal(t, `{"result":"pushed"}`, string(body))
	other := request("k2", "g2")
	_, _, _, reused := r.svc.Held(t.Context(), "k2", other.Command, other.Digest)
	require.ErrorIs(t, reused, idempotency.ErrKeyReused)
	_, parked := r.svc.Park(t.Context(), other)
	require.ErrorIs(t, parked, idempotency.ErrKeyReused)
	require.Equal(t, int64(1), r.runs.Load())
}

func TestPark_ATextOverTheLimitIsRefusedAndNothingIsKept(t *testing.T) {
	r := newRig(t)
	req := request("k1", "g1")
	req.Text = string(make([]rune, domain.MaxConfirmationRunes+1))

	_, err := r.svc.Park(t.Context(), req)

	require.ErrorIs(t, err, domain.ErrInvalid)
	list, err := r.svc.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, list.Open)
}

func TestDecide_AllowRunsTheRequestOnceAndASecondAllowReturnsTheSameResult(t *testing.T) {
	r := newRig(t)
	c := r.park(t, request("k1", "g1"))

	body, allowed, err := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes(`{"result":"pushed"}`, nil))
	require.NoError(t, err)
	again, _, err := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes(`{"result":"twice"}`, nil))
	require.NoError(t, err)
	_, _, late := r.svc.Decide(t.Context(), c.ID.String(), "deny", nil)

	require.Equal(t, `{"result":"pushed"}`, string(body))
	require.Equal(t, body, again)
	require.Equal(t, int64(1), r.runs.Load())
	require.Equal(t, domain.ConfirmationOK, allowed.Outcome)
	require.Equal(t, "Already allowed, and it ran.", refusalOf(t, late))
}

func refusalOf(t *testing.T, err error) string {
	t.Helper()
	refused, ok := errors.AsType[*confirmations.RefusedError](err)
	require.True(t, ok, "%v", err)
	return refused.Reason
}

func TestDecide_DenyRunsNothingAndTheSameRequestSaysItWasDenied(t *testing.T) {
	r := newRig(t)
	req := request("k1", "g1")
	c := r.park(t, req)

	body, denied, err := r.svc.Decide(t.Context(), c.ID.String(), "deny", r.pushes("x", nil))

	require.NoError(t, err)
	require.Nil(t, body)
	require.Equal(t, domain.ConfirmationDenied, denied.State)
	require.Zero(t, r.runs.Load())
	_, _, found, held := r.svc.Held(t.Context(), "k1", req.Command, req.Digest)
	require.True(t, found)
	require.Equal(t, domain.ConfirmationDenial, refusalOf(t, held))
	_, _, allowAfter := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes("x", nil))
	require.ErrorIs(t, allowAfter, domain.ErrConflict)
	require.Zero(t, r.runs.Load())
	fresh := r.park(t, request("k2", "g1"))
	require.NotEqual(t, c.ID, fresh.ID, "a denied request does not hold a new one back")
}

func TestDecide_ARequestThatFailsIsRecordedWithItsReasonAndIsNotRunAgain(t *testing.T) {
	r := newRig(t)
	c := r.park(t, request("k1", "g1"))

	_, failed, err := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes("", &domain.ConflictError{Reason: "The goal is not ready to push."}))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, domain.ConfirmationFailed, failed.Outcome)
	require.Equal(t, "The goal is not ready to push.", failed.Reason)
	_, _, again := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes("x", nil))
	require.Equal(t, "The goal is not ready to push.", refusalOf(t, again))
	require.Equal(t, int64(1), r.runs.Load())
}

func TestDecide_ARequestThatPanicsIsRecordedAsInterruptedAndThePanicGoesOn(t *testing.T) {
	r := newRig(t)
	c := r.park(t, request("k1", "g1"))

	require.Panics(t, func() {
		_, _, _ = r.svc.Decide(t.Context(), c.ID.String(), "allow", func(context.Context, domain.Confirmation) ([]byte, error) { panic("the push blew up") })
	})

	got, err := r.store.GetConfirmation(t.Context(), c.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationFailed, got.Outcome)
	require.Equal(t, confirmations.Interrupted, got.Reason)
}

func TestDecide_ManyAllowsAtOnceRunTheRequestOnceAndAllGetItsResult(t *testing.T) {
	r := newRig(t)
	c := r.park(t, request("k1", "g1"))
	bodies := make([]string, 8)

	var wg sync.WaitGroup
	for i := range bodies {
		wg.Go(func() {
			body, _, err := r.svc.Decide(t.Context(), c.ID.String(), "allow", r.pushes("pushed", nil))
			if err == nil {
				bodies[i] = string(body)
			}
		})
	}
	wg.Wait()

	require.Equal(t, int64(1), r.runs.Load())
	for _, b := range bodies {
		require.Equal(t, "pushed", b)
	}
}

func TestRecover_AnAllowCutByACrashNeverRunsAgainAndIsSettledByTheLedger(t *testing.T) {
	r := newRig(t)
	ran := r.park(t, request("k1", "g1"))
	cut := r.park(t, request("k2", "g2"))
	for _, c := range []domain.Confirmation{ran, cut} {
		_, err := r.store.UpdateConfirmation(t.Context(), c.ID, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
			return current.Decide(domain.ConfirmationAllow, noon)
		})
		require.NoError(t, err)
	}
	_, _, err := r.guard.Once(t.Context(), ran.Key, ran.Digest, func(context.Context) ([]byte, error) { return []byte("pushed"), nil })
	require.NoError(t, err)

	restarted := confirmations.New(r.store, r.guard, r.cards, &env{n: 100})
	require.NoError(t, restarted.Recover(t.Context()))
	t.Cleanup(restarted.Drain)

	settled, err := r.store.GetConfirmation(t.Context(), ran.ID)
	require.NoError(t, err)
	stopped, err := r.store.GetConfirmation(t.Context(), cut.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationOK, settled.Outcome)
	require.Equal(t, domain.ConfirmationFailed, stopped.Outcome)
	require.Equal(t, domain.ConfirmationStopped, stopped.Reason)
	_, _, again := restarted.Decide(t.Context(), cut.ID.String(), "allow", r.pushes("x", nil))
	require.ErrorIs(t, again, domain.ErrConflict)
	require.Zero(t, r.runs.Load(), "nothing runs by itself after a crash")
}

var errLedger = errors.New("the ledger could not be read")

type ledgerFailingOn struct {
	key  string
	next confirmations.Ledger
}

func (l ledgerFailingOn) Recorded(ctx context.Context, key string, digest domain.ArgsDigest) ([]byte, bool, error) {
	if key == l.key {
		return nil, false, errLedger
	}
	return l.next.Recorded(ctx, key, digest)
}

type followedLog struct{ from atomic.Int64 }

func (l *followedLog) Stream(ctx context.Context, after uint64, _ func(feed.Entry) error) error {
	l.from.Store(int64(after) + 1)
	<-ctx.Done()
	return ctx.Err()
}

func TestRecover_AConfirmationItCannotSettleIsReportedAndTheRestAreSettledAndFollowed(t *testing.T) {
	r := newRig(t)
	unreadable := r.park(t, request("k1", "g1"))
	cut := r.park(t, request("k2", "g2"))
	for _, c := range []domain.Confirmation{unreadable, cut} {
		_, err := r.store.UpdateConfirmation(t.Context(), c.ID, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
			return current.Decide(domain.ConfirmationAllow, noon)
		})
		require.NoError(t, err)
	}
	log := &followedLog{}
	restarted := confirmations.New(r.store, ledgerFailingOn{key: "k1", next: r.guard}, r.cards, &env{n: 100}).WithEvents(log)
	t.Cleanup(restarted.Drain)

	require.ErrorIs(t, restarted.Recover(t.Context()), errLedger)

	stopped, err := r.store.GetConfirmation(t.Context(), cut.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationFailed, stopped.Outcome)
	eventually.Until(t, func() bool { return log.from.Load() > 0 }, 5*time.Second, 5*time.Millisecond, "the event log is followed even after an error")
}

func TestSweep_AConfirmationForACardThatClosedIsClosedAndOneWithoutACardWaits(t *testing.T) {
	r := newRig(t)
	forCard := request("k1", "g1")
	forCard.Approval = "card-1"
	card := r.park(t, forCard)
	plain := r.park(t, request("k2", "g2"))
	require.NoError(t, r.svc.Sweep(t.Context()))
	stillOpen, err := r.store.GetConfirmation(t.Context(), card.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationOpen, stillOpen.State)

	r.cards.close("card-1")
	require.NoError(t, r.svc.Sweep(t.Context()))

	closed, err := r.store.GetConfirmation(t.Context(), card.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationClosed, closed.State)
	require.Equal(t, confirmations.CardClosed, closed.Reason)
	waiting, err := r.store.GetConfirmation(t.Context(), plain.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationOpen, waiting.State, "a confirmation with no card never expires")
	_, _, late := r.svc.Decide(t.Context(), card.ID.String(), "allow", r.pushes("x", nil))
	require.Equal(t, confirmations.CardClosed, refusalOf(t, late))
}

func TestShut_OnlyTheOpenConfirmationsThatMatchAreClosedWithTheGivenReason(t *testing.T) {
	r := newRig(t)
	first := r.park(t, request("k1", "g1"))
	second := r.park(t, request("k2", "g2"))
	decided := r.park(t, request("k3", "g3"))
	_, _, err := r.svc.Decide(t.Context(), decided.ID.String(), "deny", nil)
	require.NoError(t, err)

	err = r.svc.Shut(t.Context(), func(c domain.Confirmation) bool { return c.Command == "goal.ship" && c.Payload != second.Payload }, "Closed by test.")
	require.NoError(t, err)

	list, err := r.svc.List(t.Context())
	require.NoError(t, err)
	var open []domain.ConfirmationID
	for _, c := range list.Open {
		open = append(open, c.ID)
	}
	require.Equal(t, []domain.ConfirmationID{second.ID}, open)
	closed, err := r.store.GetConfirmation(t.Context(), first.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationClosed, closed.State)
	require.Equal(t, domain.ConfirmationShut, closed.Outcome)
	require.Equal(t, "Closed by test.", closed.Reason)
	_, _, err = r.svc.Decide(t.Context(), first.ID.String(), "allow", r.pushes(`{}`, nil))
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Zero(t, r.runs.Load())
	denied, err := r.store.GetConfirmation(t.Context(), decided.ID)
	require.NoError(t, err)
	require.Equal(t, domain.ConfirmationDenied, denied.State)
}
