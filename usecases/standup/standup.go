package standup

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	firstPeriod   = 24 * time.Hour
	writeBudget   = 30 * time.Second
	listedRecords = 500
	previousScan  = 50
)

var ErrUnavailable = errors.New("the standup cannot be written now")

type unavailable struct{ reason string }

func (u unavailable) Error() string { return u.reason }

func (unavailable) Is(target error) bool { return target == ErrUnavailable }

func refuse(reason string) error {
	text := cmp.Or(strings.TrimSpace(reason), "the standup cannot be written now")
	first, size := utf8.DecodeRuneInString(text)
	return unavailable{string(unicode.ToUpper(first)) + strings.TrimSuffix(text[size:], ".") + "."}
}

var ErrNotWritten = refuse("The standup could not be written. The engine log has the reason.")

type Knowledge interface {
	Tally(ctx context.Context, since, until time.Time) (KnowledgeTally, error)
}

type Records interface {
	List(ctx context.Context, in records.ListInput) (records.Listing, error)
	Write(ctx context.Context, in records.Draft) (records.View, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type Result struct {
	RecordID    string
	Uncommitted string
	CommitErr   error
}

type Service struct {
	state    State
	records  Records
	env      Environment
	budget   time.Duration
	lede     Lede
	ledeWait time.Duration
	known    Knowledge
	log      *slog.Logger
	stopped  context.Context
	stop     context.CancelFunc
	writing  sync.Mutex
	closed   bool
	pending  scheduledWrite
}

type scheduledWrite struct {
	mu      sync.Mutex
	running bool
	cut     bool
	endWait context.CancelFunc
}

func (w *scheduledWrite) begin() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running, w.cut, w.endWait = true, false, nil
}

func (w *scheduledWrite) finish() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.running, w.cut, w.endWait = false, false, nil
}

func (w *scheduledWrite) arm(endWait context.CancelFunc) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cut {
		return false
	}
	w.endWait = endWait
	return true
}

func (w *scheduledWrite) interrupt() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.running {
		return false
	}
	w.cut = true
	if w.endWait != nil {
		w.endWait()
	}
	return true
}

func New(state State, store Records, env Environment) *Service {
	stopped, stop := context.WithCancel(context.Background())
	return &Service{state: state, records: store, env: env, budget: writeBudget, ledeWait: ledeWait, log: slog.New(slog.DiscardHandler), stopped: stopped, stop: stop}
}

func (s *Service) WithKnowledge(known Knowledge) *Service {
	s.known = known
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) WithBudget(budget time.Duration) *Service {
	s.budget = budget
	return s
}

func (s *Service) Close() {
	s.stop()
	s.writing.Lock()
	defer s.writing.Unlock()
	s.closed = true
}

func (s *Service) Write(ctx context.Context) (Result, error) { return s.guarded(ctx, false) }

func (s *Service) WriteScheduled(ctx context.Context) (Result, error) { return s.guarded(ctx, true) }

func (s *Service) guarded(ctx context.Context, withLede bool) (Result, error) {
	if !s.writing.TryLock() {
		if !withLede && s.pending.interrupt() {
			return Result{}, refuse("Today's standup is being written now. It will be in Records in a moment.")
		}
		return Result{}, refuse("A standup is already being written. Try again in a moment.")
	}
	defer s.writing.Unlock()
	if s.closed {
		return Result{}, refuse("The engine is shutting down.")
	}
	if withLede {
		s.pending.begin()
		defer s.pending.finish()
	}
	result, err := s.write(ctx, withLede)
	switch {
	case err == nil:
		return result, nil
	case errors.Is(err, context.DeadlineExceeded):
		return Result{}, refuse("Writing the standup took too long. Check Records before you try again.")
	case errors.Is(err, records.ErrNamesTaken):
		return Result{}, refuse("Too many standups were written today.")
	}
	if conflict, ok := errors.AsType[*domain.ConflictError](err); ok {
		return Result{}, refuse(conflict.Reason)
	}
	return Result{}, err
}

func (s *Service) write(ctx context.Context, withLede bool) (Result, error) {
	kept := context.WithoutCancel(ctx)
	facts, err := s.gather(kept)
	if err != nil {
		return Result{}, err
	}
	if withLede {
		facts.Lede = s.askLede(ctx, facts)
	}
	return s.save(kept, facts)
}

func (s *Service) gather(ctx context.Context) (Facts, error) {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	now := s.env.Now()
	since, previous, err := s.previous(ctx, now)
	if err != nil {
		return Facts{}, err
	}
	gathered, err := s.state.Gather(ctx, Window{Since: since, Until: now})
	if err != nil {
		return Facts{}, err
	}
	decided, err := s.decided(ctx, since, now)
	if err != nil {
		return Facts{}, err
	}
	return Facts{At: now, Since: since, Previous: previous, Decided: decided, Knowledge: s.knowledgeTally(ctx, since, now), Gathered: gathered}, nil
}

func (s *Service) knowledgeTally(ctx context.Context, since, until time.Time) *KnowledgeTally {
	if s.known == nil {
		return nil
	}
	tally, err := s.known.Tally(ctx, since, until)
	if err != nil {
		s.log.WarnContext(ctx, "standup: the knowledge could not be counted, the standup leaves its line out", "error", err)
		return nil
	}
	return &tally
}

func (s *Service) save(ctx context.Context, f Facts) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	title, body := Render(f)
	view, err := s.records.Write(ctx, records.Draft{
		Type: string(domain.RecordStandup), Author: domain.RecordAuthorEngine.String(), Title: title, Body: body, At: f.At, Since: f.Since, LedeBy: f.Lede.By(),
	})
	if err != nil {
		return Result{}, err
	}
	return Result{RecordID: view.ID, Uncommitted: view.Uncommitted, CommitErr: view.CommitErr}, nil
}

func (s *Service) previous(ctx context.Context, now time.Time) (since time.Time, id string, err error) {
	created, id, found, err := s.newest(ctx, now)
	if err != nil {
		return time.Time{}, "", err
	}
	if !found {
		return now.Add(-firstPeriod), "", nil
	}
	return created, id, nil
}

func (s *Service) Latest(ctx context.Context) (created time.Time, found bool, err error) {
	created, _, found, err = s.newest(ctx, s.env.Now())
	return created, found, err
}

func (s *Service) newest(ctx context.Context, now time.Time) (created time.Time, id string, found bool, err error) {
	listing, err := s.records.List(ctx, records.ListInput{Type: string(domain.RecordStandup), Limit: previousScan})
	if err != nil {
		return time.Time{}, "", false, err
	}
	if listing.Indexing {
		return time.Time{}, "", false, refuse("The vault is still being read. Try again in a moment.")
	}
	for _, e := range listing.Records {
		if e.Readable && !e.Created.After(now) {
			return e.Created, e.ID, true, nil
		}
	}
	return time.Time{}, "", false, nil
}

func (s *Service) decided(ctx context.Context, since, until time.Time) ([]Decision, error) {
	listing, err := s.records.List(ctx, records.ListInput{Type: string(domain.RecordDecision), Limit: listedRecords})
	if err != nil {
		return nil, err
	}
	var out []Decision
	for _, e := range listing.Records {
		if e.Readable && !e.Created.Before(since) && !e.Created.After(until) {
			out = append(out, Decision{At: e.Created, ID: e.ID, Title: e.Title})
		}
	}
	return out, nil
}
