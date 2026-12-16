package bridges

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

const (
	recordRoomOne = "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f"
	recordRoomTwo = "1f2e3d4c-5b6a-4a79-8b8c-9d0e1f2a3b4c"
	recordTask    = "3b7e5a21-6c4d-4e8f-9a0b-1c2d3e4f5a6b"
	recordGoal    = "5a1c3e7b-2d4f-4a60-9b8c-1e2f3a4b5c6d"
)

var agreedMoment = time.Date(2026, 12, 1, 10, 15, 20, 700_000_000, time.UTC)

type ledgerCall struct {
	room   string
	at     time.Time
	record string
}

type ledger struct {
	mu        sync.Mutex
	views     map[string]room.RoomView
	decisions map[string][]room.DecisionView
	recorded  []ledgerCall
	getErr    error
}

func (l *ledger) Get(_ context.Context, id string) (room.RoomView, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.views[id], l.getErr
}

func (l *ledger) Decisions(_ context.Context, id string) ([]room.DecisionView, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.decisions[id], nil
}

func (l *ledger) Recorded(_ context.Context, id string, at time.Time, record string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.recorded = append(l.recorded, ledgerCall{room: id, at: at, record: record})
	view := l.views[id]
	if view.Decision != nil && view.Decision.At.Equal(at) {
		d := *view.Decision
		d.Record = record
		view.Decision = &d
		l.views[id] = view
	}
	return nil
}

func (l *ledger) Rooms(_ context.Context, f room.Filter) (room.List, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var list room.List
	for _, id := range []string{recordRoomOne, recordRoomTwo} {
		v, found := l.views[id]
		if !found || (len(f.States) > 0 && !slices.Contains(f.States, domain.RoomState(v.State))) {
			continue
		}
		list.Rooms = append(list.Rooms, v)
	}
	return list, nil
}

func (l *ledger) recordedCalls() []ledgerCall {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.recorded)
}

func partyOf(id, name, role string) room.PartyView {
	return room.PartyView{ID: id, Name: name, Role: role}
}

func decidedRoom(id, topic string, by string, at time.Time) room.RoomView {
	return room.RoomView{
		ID: id, State: "decided", Kind: "owner", Topic: topic, Task: recordTask, Goal: recordGoal, Project: "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b",
		Parties: [2]room.PartyView{partyOf("dinesh", "Dinesh", "builder"), partyOf("gilfoyle", "Gilfoyle", "builder")}, Moderator: partyOf("erlich", "Erlich", "host"),
		Said: []room.StatementView{
			{Turn: 7, Part: "answer", Persona: "dinesh", Name: "Dinesh", Stance: "agree", Text: "Fine with that."},
			{Turn: 8, Part: "answer", Persona: "gilfoyle", Name: "Gilfoyle", Stance: "agree", Text: "Agreed."},
		},
		Decision: &room.DecisionView{Text: "Use the shared helper.", Rationale: "Both rounds accept it.", By: by, At: at},
	}
}

func newLedger(views ...room.RoomView) *ledger {
	l := &ledger{views: map[string]room.RoomView{}, decisions: map[string][]room.DecisionView{}}
	for _, v := range views {
		l.views[v.ID] = v
		if v.Decision != nil {
			l.decisions[v.ID] = []room.DecisionView{*v.Decision}
		}
	}
	return l
}

type recordRig struct {
	t       *testing.T
	dir     string
	records *records.Service
	ledger  *ledger
	logged  *bytes.Buffer
	sink    *roomRecords
}

func newRecordRig(t *testing.T, views ...room.RoomView) *recordRig {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "vault")
	vault, err := vaultfs.Open(dir, vaultfs.Git{PathEnv: os.Getenv("PATH"), Scratch: filepath.Join(t.TempDir(), "scratch")})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, vault.Close()) })
	svc := records.New(vault, vault, atTime{agreedMoment})
	svc.Start()
	t.Cleanup(svc.Close)
	<-svc.Ready()
	logged := &bytes.Buffer{}
	l := newLedger(views...)
	return &recordRig{t: t, dir: dir, records: svc, ledger: l, logged: logged, sink: newRoomRecords(l, svc, slog.New(slog.NewTextHandler(logged, nil)))}
}

func (r *recordRig) files() []string {
	r.t.Helper()
	matches, err := filepath.Glob(filepath.Join(r.dir, "decisions", "*.md"))
	require.NoError(r.t, err)
	slices.Sort(matches)
	return matches
}

func (r *recordRig) read(path string) string {
	r.t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(r.t, err)
	return string(raw)
}

func (r *recordRig) all() string {
	var b strings.Builder
	for _, f := range r.files() {
		b.WriteString(r.read(f))
	}
	return b.String()
}

func TestRoomRecords_AnAgreementWritesOneRecordByTheEngineAndTheRoomLearnsItsID(t *testing.T) {
	r := newRecordRig(t, decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment))

	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	require.Len(t, r.files(), 1)
	text := r.read(r.files()[0])
	require.Contains(t, text, `decided_by: "engine"`)
	require.Contains(t, text, `author: "erlich"`)
	require.Contains(t, text, `item: "`+recordRoomOne+`"`)
	require.Contains(t, text, "War room: Where does the limiter live?")
	require.Contains(t, text, "- Dinesh\n- Gilfoyle")
	require.Contains(t, text, "Dinesh answered agree.")
	require.Equal(t, []ledgerCall{{room: recordRoomOne, at: agreedMoment, record: "decisions/2026-12-01-where-does-the-limiter-live"}}, r.ledger.recordedCalls())
}

func TestRoomRecords_TheOwnersDecisionWritesOneRecordDecidedByTheOwner(t *testing.T) {
	view := decidedRoom(recordRoomOne, "Where does the limiter live?", "owner", agreedMoment)
	view.Kind, view.Task, view.Goal = "owner", "", ""

	r := newRecordRig(t, view)
	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	require.Len(t, r.files(), 1)
	text := r.read(r.files()[0])
	require.Contains(t, text, `decided_by: "owner"`)
	require.NotContains(t, text, "## Answers", "the room had no proposal, so there is nothing the parties answered")
	require.NotContains(t, text, "answered")
}

func TestRoomRecords_AnOwnerDecisionAfterADeadlockShowsTheProposalAndTheObjectionItFollowed(t *testing.T) {
	view := decidedRoom(recordRoomOne, "Where does the limiter live?", "owner", agreedMoment)
	view.Said = []room.StatementView{
		{Turn: 6, Part: "proposal", Persona: "erlich", Name: "Erlich", Text: "Use the shared helper.", Rationale: "Both rounds accept it."},
		{Turn: 7, Part: "answer", Persona: "dinesh", Name: "Dinesh", Stance: "agree", Text: "Fine with that."},
		{Turn: 8, Part: "answer", Persona: "gilfoyle", Name: "Gilfoyle", Stance: "object", Text: "It drops a part I still need."},
	}
	view.Decision = &room.DecisionView{Text: "Put it in the middleware.", By: "owner", At: agreedMoment}
	r := newRecordRig(t, view)

	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	text := r.read(r.files()[0])
	require.Contains(t, text, "The host proposed:\n\n> Use the shared helper.")
	require.Contains(t, text, "Gilfoyle answered object.\n\n> It drops a part I still need.")
	require.Contains(t, text, "> Put it in the middleware.")
}

func TestRoomRecords_TheSameHookTwiceWritesOneRecordAndNamesTheRecordOnce(t *testing.T) {
	r := newRecordRig(t, decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment))

	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))
	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	require.Len(t, r.files(), 1)
	require.Len(t, r.ledger.recordedCalls(), 1, "a room that already knows its record is not told again")
}

func overruledRoom(t *testing.T, replacesKnown bool) (room.RoomView, []room.DecisionView) {
	t.Helper()
	later := agreedMoment.Add(time.Hour)
	view := decidedRoom(recordRoomOne, "Where does the limiter live?", "owner", later)
	view.Decision.Text, view.Decision.Rationale = "Put it in its own package.", ""
	decisions := []room.DecisionView{
		{Text: "Use the shared helper.", Rationale: "Both rounds accept it.", By: "engine", At: agreedMoment},
		{Text: "Put it in its own package.", By: "owner", At: later},
	}
	if replacesKnown {
		decisions[1].Replaces = "decisions/2026-12-01-where-does-the-limiter-live"
		view.Decision.Replaces = decisions[1].Replaces
	}
	return view, decisions
}

func TestRoomRecords_AnOverruleIsASecondRecordThatLinksTheAgreementsRecord(t *testing.T) {
	view, decisions := overruledRoom(t, true)
	r := newRecordRig(t, decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment))
	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))
	r.ledger.mu.Lock()
	r.ledger.views[recordRoomOne], r.ledger.decisions[recordRoomOne] = view, decisions
	r.ledger.mu.Unlock()

	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	require.Len(t, r.files(), 2)
	require.Contains(t, r.all(), `decided_by: "owner"`)
	require.Contains(t, r.all(), "This replaces [[decisions/2026-12-01-where-does-the-limiter-live]].")
	overrule := r.read(filepath.Join(r.dir, "decisions", "2026-12-01-where-does-the-limiter-live-2.md"))
	require.NotContains(t, overrule, "answered", "the parties answered another proposal, not the owner's decision")
	require.NotContains(t, overrule, "## Answers")
	require.Contains(t, r.read(filepath.Join(r.dir, "decisions", "2026-12-01-where-does-the-limiter-live.md")), "Dinesh answered agree.", "the agreement keeps its answers")
}

func TestRoomRecords_AnOverruleInTheSameSecondAsTheDecisionBeforeItGetsNoRecordAndTheEarlierRecordIsNotPinnedOnIt(t *testing.T) {
	r := newRecordRig(t, decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment))
	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))
	view, decisions := overruledRoom(t, true)
	view.Decision.At = agreedMoment.Add(100 * time.Millisecond)
	decisions[1].At = view.Decision.At
	r.ledger.mu.Lock()
	r.ledger.views[recordRoomOne], r.ledger.decisions[recordRoomOne] = view, decisions
	r.ledger.mu.Unlock()

	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	require.Len(t, r.files(), 1)
	require.Len(t, r.ledger.recordedCalls(), 1, "the agreement's record is not named as the overrule's")
}

func TestRoomRecords_AnOverruleBeforeTheAgreementHadARecordWritesBothInOrderAndLinksThemByDecisionTime(t *testing.T) {
	view, decisions := overruledRoom(t, false)
	r := newRecordRig(t, view)
	r.ledger.decisions[recordRoomOne] = decisions

	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))

	require.Len(t, r.files(), 2)
	require.Contains(t, r.all(), `decided_by: "engine"`)
	require.Contains(t, r.all(), `decided_by: "owner"`)
	require.Contains(t, r.all(), "This replaces [[decisions/2026-12-01-where-does-the-limiter-live]].")
	calls := r.ledger.recordedCalls()
	require.Len(t, calls, 1, "only the decision the room stands on is named to the room")
	require.True(t, calls[0].at.Equal(agreedMoment.Add(time.Hour)))
	require.Equal(t, "decisions/2026-12-01-where-does-the-limiter-live-2", calls[0].record)
}

func TestRoomRecords_ACatchUpWritesTheRecordOfEveryDecidedRoomThatHasNoneAndASecondStartWritesNothing(t *testing.T) {
	hooked := decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment)
	neverHooked := decidedRoom(recordRoomTwo, "Which helper do we share?", "owner", agreedMoment.Add(time.Minute))
	neverHooked.Task, neverHooked.Goal = "", ""
	escalated := room.RoomView{ID: "00000000-0000-4000-8000-0000000000aa", State: "escalated"}
	r := newRecordRig(t, hooked, neverHooked, escalated)
	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))
	require.Len(t, r.files(), 1)

	first, err := r.sink.catchUpNow(t.Context())
	require.NoError(t, err)
	second, err := r.sink.catchUpNow(t.Context())
	require.NoError(t, err)

	require.Equal(t, 2, first, "both decided rooms were looked at, the escalated one was not")
	require.Equal(t, 2, second)
	require.Len(t, r.files(), 2, "one record per room, and the second start writes nothing")
	require.Contains(t, r.all(), `item: "`+recordRoomTwo+`"`)
	require.NotContains(t, r.all(), "00000000-0000-4000-8000-0000000000aa")
}

func TestRoomRecords_ACatchUpWritesAnOverrulesLostRecordWhileTheAgreementsRecordStaysAsItWas(t *testing.T) {
	view, decisions := overruledRoom(t, true)
	r := newRecordRig(t, decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment))
	require.NoError(t, r.sink.record(t.Context(), recordRoomOne))
	agreement := filepath.Join(r.dir, "decisions", "2026-12-01-where-does-the-limiter-live.md")
	before := r.read(agreement)
	r.ledger.mu.Lock()
	r.ledger.views[recordRoomOne], r.ledger.decisions[recordRoomOne] = view, decisions
	r.ledger.mu.Unlock()

	_, err := r.sink.catchUpNow(t.Context())
	require.NoError(t, err)
	_, err = r.sink.catchUpNow(t.Context())
	require.NoError(t, err)

	require.Len(t, r.files(), 2)
	require.Equal(t, before, r.read(agreement))
	require.Contains(t, r.read(filepath.Join(r.dir, "decisions", "2026-12-01-where-does-the-limiter-live-2.md")), `decided_by: "owner"`)
}

func TestRoomRecords_AFailureToReadARoomIsLoggedAndTheNextRoomIsStillRecorded(t *testing.T) {
	good := decidedRoom(recordRoomTwo, "Which helper do we share?", "engine", agreedMoment)
	r := newRecordRig(t, good)
	broken := &failingFirst{ledger: r.ledger}
	r.sink = newRoomRecords(broken, r.records, slog.New(slog.NewTextHandler(r.logged, nil)))

	written, err := r.sink.catchUpNow(t.Context())

	require.Error(t, err)
	require.Equal(t, 1, written)
	require.Len(t, r.files(), 1)
}

type failingFirst struct{ *ledger }

func (f *failingFirst) Rooms(ctx context.Context, filter room.Filter) (room.List, error) {
	list, err := f.ledger.Rooms(ctx, filter)
	list.Rooms = append([]room.RoomView{{ID: recordRoomOne, State: "decided"}}, list.Rooms...)
	return list, err
}

func (f *failingFirst) Get(ctx context.Context, id string) (room.RoomView, error) {
	if id == recordRoomOne {
		return room.RoomView{}, errors.New("the room cannot be read")
	}
	return f.ledger.Get(ctx, id)
}

func TestRoomRecords_TheHookLogsAFailureInsteadOfFailingTheDecision(t *testing.T) {
	r := newRecordRig(t)
	r.ledger.getErr = errors.New("the store is down")
	name, err := domain.ParseRoomID(recordRoomOne)
	require.NoError(t, err)
	opened, _, err := domain.OpenRoom(domain.RoomOpening{
		ID: name, Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich", Topic: mustTopic(t, "Where?"),
	}, agreedMoment)
	require.NoError(t, err)

	r.sink.write(t.Context(), opened)
	r.sink.running.Wait()

	require.Contains(t, r.logged.String(), "the store is down")
	require.Empty(t, r.files())
}

func mustTopic(t *testing.T, text string) domain.RoomTopic {
	t.Helper()
	topic, err := domain.ParseRoomTopic(text)
	require.NoError(t, err)
	return topic
}

type blockingLedger struct {
	*ledger
	asked     chan struct{}
	cancelled chan struct{}
}

func (b *blockingLedger) Rooms(ctx context.Context, _ room.Filter) (room.List, error) {
	close(b.asked)
	<-ctx.Done()
	close(b.cancelled)
	return room.List{}, ctx.Err()
}

func TestRoomRecords_CloseCancelsACatchUpThatIsStillWaitingAndWaitsForIt(t *testing.T) {
	r := newRecordRig(t)
	blocked := &blockingLedger{ledger: r.ledger, asked: make(chan struct{}), cancelled: make(chan struct{})}
	r.sink = newRoomRecords(blocked, r.records, slog.New(slog.NewTextHandler(r.logged, nil)))
	r.sink.catchUp()
	<-blocked.asked

	r.sink.close()

	select {
	case <-blocked.cancelled:
	default:
		t.Fatal("close returned before the catch-up saw its context cancelled")
	}
	require.NotContains(t, r.logged.String(), "level=WARN", "a stop is not a failure")
}

type gatedLedger struct {
	*ledger
	release chan struct{}
}

func (g *gatedLedger) Get(ctx context.Context, id string) (room.RoomView, error) {
	<-g.release
	return g.ledger.Get(ctx, id)
}

func TestRoomRecords_TheHookReturnsAtOnceSoTheOwnersDecisionDoesNotWaitForGit(t *testing.T) {
	r := newRecordRig(t, decidedRoom(recordRoomOne, "Where does the limiter live?", "engine", agreedMoment))
	gated := &gatedLedger{ledger: r.ledger, release: make(chan struct{})}
	r.sink = newRoomRecords(gated, r.records, slog.New(slog.NewTextHandler(r.logged, nil)))
	opened, _, err := domain.OpenRoom(domain.RoomOpening{
		ID: domain.RoomID(recordRoomOne), Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich", Topic: mustTopic(t, "Where?"),
	}, agreedMoment)
	require.NoError(t, err)

	returned := make(chan struct{})
	go func() {
		r.sink.write(t.Context(), opened)
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(10 * time.Second):
		t.Fatal("the hook waited for the record")
	}
	require.Empty(t, r.files())
	close(gated.release)
	r.sink.running.Wait()
	require.Len(t, r.files(), 1)
}
