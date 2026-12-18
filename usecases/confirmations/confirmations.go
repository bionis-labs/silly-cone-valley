package confirmations

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/idempotency"
)

const (
	SettledShown = 20
	followRetry  = 2 * time.Second
	CardClosed   = "The card it was for closed before you decided."
	Interrupted  = "It stopped before it finished. Ask again."
)

type Snapshot struct {
	AsOf    uint64
	Live    []domain.Confirmation
	Settled []domain.Confirmation
}

type Repository interface {
	ParkConfirmation(ctx context.Context, c domain.Confirmation, events ...domain.Event) (domain.Confirmation, error)
	UpdateConfirmation(ctx context.Context, id domain.ConfirmationID, change func(domain.Confirmation) (domain.Confirmation, []domain.Event, error)) (domain.Confirmation, error)
	GetConfirmation(ctx context.Context, id domain.ConfirmationID) (domain.Confirmation, error)
	ConfirmationByKey(ctx context.Context, key string) (domain.Confirmation, bool, error)
	Confirmations(ctx context.Context, settled int) (Snapshot, error)
}

type Ledger interface {
	Recorded(ctx context.Context, key string, digest domain.ArgsDigest) ([]byte, bool, error)
}

type Cards interface {
	CardOpen(ctx context.Context, id domain.ApprovalID) (bool, error)
}

type Events interface {
	Stream(ctx context.Context, after uint64, send func(feed.Entry) error) error
}

type Environment interface {
	Now() time.Time
	NewID() string
	After(d time.Duration) <-chan time.Time
}

type Runner func(ctx context.Context, c domain.Confirmation) ([]byte, error)

type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return domain.ErrConflict.Error() + ": " + e.Reason }

func (e *RefusedError) Is(target error) bool { return target == domain.ErrConflict }

type Service struct {
	repo   Repository
	ledger Ledger
	cards  Cards
	env    Environment
	events Events
	log    *slog.Logger
	locks  sync.Map

	root   context.Context
	cancel context.CancelFunc
	loops  sync.WaitGroup
}

func New(repo Repository, ledger Ledger, cards Cards, env Environment) *Service {
	root, cancel := context.WithCancel(context.Background())
	return &Service{repo: repo, ledger: ledger, cards: cards, env: env, log: slog.New(slog.DiscardHandler), root: root, cancel: cancel}
}

func (s *Service) WithEvents(events Events) *Service {
	s.events = events
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func refused(err error) error {
	if c, ok := errors.AsType[*domain.ConflictError](err); ok {
		return &RefusedError{Reason: c.Reason}
	}
	return err
}

func (s *Service) Park(ctx context.Context, req domain.ConfirmationRequest) (domain.Confirmation, error) {
	id, err := domain.ParseConfirmationID(s.env.NewID())
	if err != nil {
		return domain.Confirmation{}, err
	}
	c, events, err := domain.RequestConfirmation(id, req, s.env.Now())
	if err != nil {
		return domain.Confirmation{}, err
	}
	held, err := s.repo.ParkConfirmation(context.WithoutCancel(ctx), c, events...)
	switch {
	case err != nil:
		return domain.Confirmation{}, err
	case held.ID == c.ID:
		return held, nil
	case !held.Same(req.Command, req.Digest):
		return domain.Confirmation{}, idempotency.ErrKeyReused
	}
	return held, refused(held.Refusal())
}

func (s *Service) Held(ctx context.Context, key, command string, digest domain.ArgsDigest) (domain.Confirmation, []byte, bool, error) {
	held, found, err := s.repo.ConfirmationByKey(ctx, key)
	switch {
	case err != nil || !found:
		return domain.Confirmation{}, nil, false, err
	case !held.Same(command, digest):
		return domain.Confirmation{}, nil, true, idempotency.ErrKeyReused
	case held.Outcome == domain.ConfirmationOK:
		body, ran, err := s.ledger.Recorded(ctx, held.Key, held.Digest)
		if err != nil || ran {
			return held, body, true, err
		}
	}
	return held, nil, true, refused(held.Refusal())
}

func (s *Service) lock(id domain.ConfirmationID) func() {
	held, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	mu := held.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) Decide(ctx context.Context, id, decision string, run Runner) ([]byte, domain.Confirmation, error) {
	ctx = context.WithoutCancel(ctx)
	cid, err := domain.ParseConfirmationID(id)
	if err != nil {
		return nil, domain.Confirmation{}, err
	}
	d, err := domain.ParseConfirmationDecision(decision)
	if err != nil {
		return nil, domain.Confirmation{}, err
	}
	defer s.lock(cid)()
	decidedNow := false
	c, err := s.repo.UpdateConfirmation(ctx, cid, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		next, events, err := current.Decide(d, s.env.Now())
		decidedNow = len(events) > 0
		return next, events, err
	})
	if err != nil {
		return nil, c, refused(err)
	}
	switch {
	case d == domain.ConfirmationDeny:
		return nil, c, nil
	case c.Outcome == domain.ConfirmationOK:
		body, found, err := s.ledger.Recorded(ctx, c.Key, c.Digest)
		if err == nil && !found {
			err = &RefusedError{Reason: "Already allowed, and it ran."}
		}
		return body, c, err
	case !decidedNow:
		return nil, c, refused(c.Refusal())
	}
	settled := false
	defer func() {
		if !settled {
			s.finish(ctx, cid, domain.ConfirmationFailed, Interrupted)
		}
	}()
	body, runErr := run(ctx, c)
	settled = true
	if runErr != nil {
		return body, s.finish(ctx, cid, domain.ConfirmationFailed, reasonOf(runErr)), runErr
	}
	return body, s.finish(ctx, cid, domain.ConfirmationOK, ""), nil
}

func (s *Service) finish(ctx context.Context, id domain.ConfirmationID, outcome domain.ConfirmationOutcome, reason string) domain.Confirmation {
	finished, err := s.repo.UpdateConfirmation(ctx, id, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return current.Finish(outcome, reason, s.env.Now())
	})
	if err != nil {
		s.log.Warn("confirmations: the outcome of an allowed request could not be recorded", "confirmation", id, "error", err)
		finished, _ = s.repo.GetConfirmation(ctx, id)
	}
	return finished
}

func reasonOf(err error) string {
	if c, ok := errors.AsType[*domain.ConflictError](err); ok {
		return c.Reason
	}
	if v, ok := errors.AsType[*domain.ValidationError](err); ok {
		return v.Reason
	}
	return err.Error()
}

type Listing struct {
	AsOf   uint64
	Open   []domain.Confirmation
	Recent []domain.Confirmation
}

func (s *Service) List(ctx context.Context) (Listing, error) {
	snap, err := s.repo.Confirmations(ctx, SettledShown)
	if err != nil {
		return Listing{}, err
	}
	out := Listing{AsOf: snap.AsOf, Open: []domain.Confirmation{}, Recent: []domain.Confirmation{}}
	for _, c := range snap.Live {
		if c.State == domain.ConfirmationOpen {
			out.Open = append(out.Open, c)
		} else {
			out.Recent = append(out.Recent, c)
		}
	}
	out.Recent = append(out.Recent, snap.Settled...)
	return out, nil
}

func (s *Service) Recover(ctx context.Context) error {
	snap, err := s.repo.Confirmations(ctx, 0)
	errs := []error{err}
	for _, c := range snap.Live {
		if c.Unfinished() {
			errs = append(errs, s.settleCut(ctx, c))
		}
	}
	errs = append(errs, s.Sweep(ctx))
	s.follow(snap.AsOf)
	return errors.Join(errs...)
}

func (s *Service) settleCut(ctx context.Context, c domain.Confirmation) error {
	_, ran, err := s.ledger.Recorded(ctx, c.Key, c.Digest)
	if err != nil {
		return err
	}
	outcome, reason := domain.ConfirmationFailed, domain.ConfirmationStopped
	if ran {
		outcome, reason = domain.ConfirmationOK, ""
	}
	_, err = s.repo.UpdateConfirmation(ctx, c.ID, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
		return current.Finish(outcome, reason, s.env.Now())
	})
	return err
}

func (s *Service) Sweep(ctx context.Context) error {
	snap, err := s.repo.Confirmations(ctx, 0)
	if err != nil {
		return err
	}
	for _, c := range snap.Live {
		if c.State != domain.ConfirmationOpen || c.Approval == "" {
			continue
		}
		open, err := s.cards.CardOpen(ctx, c.Approval)
		if err != nil || open {
			if err != nil {
				return err
			}
			continue
		}
		unlock := s.lock(c.ID)
		_, err = s.repo.UpdateConfirmation(ctx, c.ID, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
			return current.Finish(domain.ConfirmationShut, CardClosed, s.env.Now())
		})
		unlock()
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Shut(ctx context.Context, match func(domain.Confirmation) bool, reason string) error {
	snap, err := s.repo.Confirmations(ctx, 0)
	if err != nil {
		return err
	}
	var errs []error
	for _, c := range snap.Live {
		if c.State != domain.ConfirmationOpen || !match(c) {
			continue
		}
		unlock := s.lock(c.ID)
		_, err := s.repo.UpdateConfirmation(ctx, c.ID, func(current domain.Confirmation) (domain.Confirmation, []domain.Event, error) {
			return current.Finish(domain.ConfirmationShut, reason, s.env.Now())
		})
		unlock()
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func closesCards(e domain.Event) bool {
	switch e.(type) {
	case domain.ApprovalDecided, domain.ApprovalExpired, domain.RunEnded:
		return true
	}
	return false
}

func (s *Service) follow(after uint64) {
	if s.events == nil || s.root.Err() != nil {
		return
	}
	kick := make(chan struct{}, 1)
	s.loops.Go(func() {
		for {
			select {
			case <-kick:
				if err := s.Sweep(s.root); err != nil && s.root.Err() == nil {
					s.log.Warn("confirmations: the open confirmations could not be checked against their cards", "error", err)
				}
			case <-s.root.Done():
				return
			}
		}
	})
	s.loops.Go(func() {
		for s.root.Err() == nil {
			err := s.events.Stream(s.root, after, func(e feed.Entry) error {
				if closesCards(e.Event) {
					select {
					case kick <- struct{}{}:
					default:
					}
				}
				after = e.Seq
				return nil
			})
			if s.root.Err() != nil {
				return
			}
			s.log.Warn("confirmations: the event log could not be followed, starting again", "error", err)
			select {
			case <-s.env.After(followRetry):
			case <-s.root.Done():
				return
			}
		}
	})
}

func (s *Service) Drain() {
	s.cancel()
	s.loops.Wait()
}
