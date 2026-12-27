package review

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	defaultPollEvery = 2 * time.Second
	stopGrace        = 15 * time.Second
)

var (
	ErrNoVerdict       = errors.New("review: the reviewer's run ended without a verdict")
	ErrReviewerStopped = errors.New("review: the reviewer process stopped before giving a verdict")
	ErrReviewAbandoned = errors.New("review: the task was cancelled or changed while it was being reviewed")
	ErrReviewNotNeeded = errors.New("review: the owner no longer wants this review of the task")
)

type Settings struct {
	PollEvery time.Duration
	Logger    *slog.Logger
}

const LookPrefix = "review-"

type Request struct {
	Task       domain.Task
	Gate       domain.Gate
	Subject    domain.Subject
	Repository domain.Repository
	Goal       domain.Goal
	Notes      []string
	Places     []Place
}

type Service struct {
	roster   Roster
	runs     Runs
	git      Git
	env      Environment
	tasks    Tasks
	research Research
	asks     Asks
	settings Settings
	mu       sync.Mutex
	live     map[domain.RunID]*session
	woken    chan struct{}
	absent   map[domain.TaskID]domain.Role
}

func New(roster Roster, runs Runs, git Git, env Environment) *Service {
	return &Service{
		roster: roster, runs: runs, git: git, env: env, live: map[domain.RunID]*session{}, woken: make(chan struct{}), absent: map[domain.TaskID]domain.Role{},
		settings: Settings{PollEvery: defaultPollEvery, Logger: slog.New(slog.DiscardHandler)},
	}
}

func (s *Service) WithTasks(tasks Tasks) *Service {
	s.tasks = tasks
	return s
}

func (s *Service) WithAsks(asks Asks) *Service {
	s.asks = asks
	return s
}

func (s *Service) AsksChanged() { s.wake() }

func (s *Service) WithSettings(settings Settings) *Service {
	s.settings = Settings{
		PollEvery: cmp.Or(settings.PollEvery, defaultPollEvery),
		Logger:    cmp.Or(settings.Logger, slog.New(slog.DiscardHandler)),
	}
	return s
}

func (s *Service) Review(ctx context.Context, req Request) (domain.Review, error) {
	if err := validate(req); err != nil {
		return domain.Review{}, err
	}
	sess := newSession(req)
	var dir string
	for _, p := range sess.places {
		if !p.changed() {
			continue
		}
		look, inPlace := p.Repository.String(), p.Folder != nil
		if !inPlace {
			var err error
			if look, err = s.git.Look(ctx, p.Repository, LookPrefix+req.Task.ID().String()+"-"+p.Subject.Commit().String(), p.Subject.Commit()); err != nil {
				return domain.Review{}, fmt.Errorf("review: check out the submitted commit: %w", err)
			}
			defer s.discard(p.Repository, look)
		}
		sess.dirs[p.Root] = look
		sess.roots = append(sess.roots, domain.RootPlace{Root: p.Root, Folder: look, InPlace: inPlace})
		if dir == "" {
			dir = look
		}
	}
	if detachedFor(req.Task) {
		var err error
		if sess.research, err = s.researchCheckOf(ctx, req); err != nil {
			return domain.Review{}, err
		}
	}
	for {
		if err := s.waitForAnswer(ctx, sess.req); err != nil {
			return domain.Review{}, err
		}
		id, err := s.start(ctx, sess, dir)
		if err != nil {
			return domain.Review{}, err
		}
		review, err := s.await(ctx, sess)
		s.finish(id)
		if err == nil {
			review = review.By(sess.reviewer())
		}
		if !errors.Is(err, ErrNoVerdict) || sess.stoppedByBreaker() != "" {
			return review, err
		}
		waited, waitErr := s.waitedIn(ctx, id)
		if waitErr != nil {
			return domain.Review{}, waitErr
		}
		if !waited {
			return review, err
		}
		sess = sess.fresh()
	}
}

func (s *Service) waitedIn(ctx context.Context, id domain.RunID) (bool, error) {
	if s.asks == nil {
		return false, nil
	}
	waited, err := s.asks.WaitedIn(ctx, id)
	if err != nil {
		return false, fmt.Errorf("review: read whether the reviewer waited for an answer: %w", err)
	}
	return waited, nil
}

func (s *Service) waitForAnswer(ctx context.Context, req Request) error {
	if s.asks == nil {
		return nil
	}
	for {
		woken := s.waiter()
		holds, err := s.asks.Holds(ctx)
		if err != nil {
			return fmt.Errorf("review: read the open questions: %w", err)
		}
		if !holds.Review(req.Task.ID()) {
			return nil
		}
		if err := s.stillWanted(ctx, req); err != nil {
			return err
		}
		select {
		case <-woken:
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
}

func validate(req Request) error {
	switch {
	case req.Gate.Kind() != domain.GateReview:
		return fmt.Errorf("%w: the gate %s is not a review gate", domain.ErrInvalid, req.Gate.ID())
	case req.Task.State() != domain.TaskStateVerifying:
		return fmt.Errorf("%w: a %s task has nothing to review", domain.ErrConflict, req.Task.State())
	case req.Subject != req.Task.Submitted():
		return fmt.Errorf("%w: the commit is not the one the task submitted", domain.ErrConflict)
	case req.Repository == domain.Repository{}:
		return fmt.Errorf("%w: the task's repository is not known", domain.ErrInvalid)
	}
	return nil
}

func (s *Service) await(ctx context.Context, sess *session) (domain.Review, error) {
	var abandoned error
	for abandoned == nil {
		select {
		case <-sess.verdict:
		case <-sess.ended:
		case <-ctx.Done():
		case <-s.env.After(s.settings.PollEvery):
			abandoned = s.abandoned(ctx, sess.req)
			continue
		}
		break
	}
	if review, ok := sess.seal(); ok {
		return review, nil
	}
	switch {
	case abandoned != nil:
		return domain.Review{}, abandoned
	case ctx.Err() != nil:
		return domain.Review{}, context.Cause(ctx)
	case sess.stoppedByBreaker() != "":
		return domain.Review{}, fmt.Errorf("%w: %s", ErrNoVerdict, sess.stoppedByBreaker())
	case sess.lostItsProcess():
		return domain.Review{}, ErrReviewerStopped
	}
	return domain.Review{}, ErrNoVerdict
}

func (s *Service) abandoned(ctx context.Context, req Request) error {
	_, err := s.current(ctx, req)
	return err
}

func (s *Service) stillWanted(ctx context.Context, req Request) error {
	current, err := s.current(ctx, req)
	if err == nil && !current.Review().Wants(current.Kind(), req.Gate.ID()) {
		return ErrReviewNotNeeded
	}
	return err
}

func (s *Service) current(ctx context.Context, req Request) (domain.Task, error) {
	if s.tasks == nil || ctx.Err() != nil {
		return req.Task, nil
	}
	current, err := s.tasks.GetTask(ctx, req.Task.ID())
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return domain.Task{}, fmt.Errorf("%w: the task is gone", ErrReviewAbandoned)
	case err != nil:
		return req.Task, nil
	case current.State() != domain.TaskStateVerifying || current.Submitted() != req.Subject:
		return domain.Task{}, fmt.Errorf("%w: it is %s now", ErrReviewAbandoned, current.State())
	}
	return current, nil
}

func (s *Service) discard(repository domain.Repository, dir string) {
	if err := s.git.Unlook(context.Background(), repository, dir); err != nil {
		s.settings.Logger.Warn("review: the reviewer's worktree could not be removed", "dir", dir, "error", err)
	}
}

func (s *Service) finish(id domain.RunID) {
	ctx, cancel := context.WithTimeout(context.Background(), stopGrace)
	defer cancel()
	if err := s.runs.Stop(ctx, id); err != nil {
		s.settings.Logger.Warn("review: the reviewer's run could not be stopped", "run", id.String(), "error", err)
	}
	s.runs.Close(id)
	s.mu.Lock()
	delete(s.live, id)
	s.mu.Unlock()
}

func (s *Service) WaitingForReviewer() map[domain.TaskID]domain.Role {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.absent)
}

func (s *Service) noteAbsent(ctx context.Context, id domain.TaskID, role domain.Role, absent bool) {
	s.mu.Lock()
	_, was := s.absent[id]
	if absent {
		s.absent[id] = role
	} else {
		delete(s.absent, id)
	}
	s.mu.Unlock()
	if absent && !was && s.tasks != nil {
		_, err := s.tasks.UpdateTask(context.WithoutCancel(ctx), id, func(t domain.Task) (domain.Task, []domain.Event, error) {
			return t.ReviewWaiting(role, s.env.Now())
		})
		if err != nil && !errors.Is(err, domain.ErrConflict) {
			s.settings.Logger.Warn("review: the wait for a reviewer could not be noted on the task", "task", id.String(), "error", err)
		}
	}
}

func (s *Service) Arrived() { s.wake() }

func (s *Service) start(ctx context.Context, sess *session, dir string) (domain.RunID, error) {
	var last error
	task, role := sess.req.Task.ID(), sess.req.Gate.Role()
	defer s.noteAbsent(context.WithoutCancel(ctx), task, role, false)
	for {
		woken := s.waiter()
		candidates, err := s.reviewers(ctx, sess.req.Task.Persona(), role)
		if err != nil {
			return "", err
		}
		if asked := sess.reviewer(); slices.ContainsFunc(candidates, func(p domain.Persona) bool { return p.ID() == asked }) {
			candidates = slices.DeleteFunc(candidates, func(p domain.Persona) bool { return p.ID() != asked })
		}
		if err := s.stillWanted(ctx, sess.req); err != nil {
			return "", err
		}
		if len(candidates) == 0 {
			s.noteAbsent(ctx, task, role, true)
			select {
			case <-woken:
			case <-s.env.After(s.settings.PollEvery):
			case <-ctx.Done():
				return "", context.Cause(ctx)
			}
			continue
		}
		s.noteAbsent(ctx, task, role, false)
		for _, persona := range candidates {
			id, err := s.tryStart(ctx, sess, persona, dir)
			if err == nil {
				return id, nil
			}
			if !retryable(err) {
				return "", err
			}
			last = err
		}
		select {
		case <-woken:
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return "", fmt.Errorf("%w: no reviewer was free, last reason: %v", context.Cause(ctx), last)
		}
	}
}

func retryable(err error) bool {
	return errors.Is(err, run.ErrRunBusy) || errors.Is(err, run.ErrLanePaused) || errors.Is(err, run.ErrPersonaChanged)
}

func (s *Service) tryStart(ctx context.Context, sess *session, persona domain.Persona, dir string) (domain.RunID, error) {
	if err := s.runs.CanStart(ctx, persona.ID()); err != nil {
		return "", err
	}
	id, err := domain.ParseRunID(s.env.NewID())
	if err != nil {
		return "", err
	}
	fresh := s.runs.FreshSubagents(ctx, persona.ID())
	var modes []PromptMode
	if !fresh {
		modes = append(modes, WithoutSubagent)
	}
	s.mu.Lock()
	s.live[id] = sess
	s.mu.Unlock()
	asked := sess.reviewer()
	sess.startedBy(persona.ID())
	err = s.runs.Start(ctx, StartRun{
		RunID: id, Persona: persona.ID(), Workspace: dir, Roots: sess.roots,
		Prompt:   BuildReviewPrompt(sess.req.Task, sess.req.Goal, sess.req.Gate, sess.req.Notes, modes...) + rootsNote(sess) + folderNote(sess),
		Detached: detachedFor(sess.req.Task), FreshReviewer: !detachedFor(sess.req.Task) && !sess.req.Gate.Light() && fresh, Web: sess.research.web, Agent: s,
	})
	if err != nil {
		s.mu.Lock()
		delete(s.live, id)
		s.mu.Unlock()
		s.runs.Close(id)
		sess.startedBy(asked)
		return "", err
	}
	return id, nil
}

func (s *Service) reviewers(ctx context.Context, author domain.PersonaID, role domain.Role) ([]domain.Persona, error) {
	snap, err := s.roster.Snapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("review: read the roster: %w", err)
	}
	var out []domain.Persona
	for _, p := range snap.Personas {
		if p.Role() == role && p.ID() != author && !p.ChangeWaits() {
			out = append(out, p)
		}
	}
	return out, nil
}
