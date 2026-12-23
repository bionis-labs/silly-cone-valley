package run

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	defaultStartGap = time.Second
	firstBackoff    = 5 * time.Minute
	longestBackoff  = time.Hour
	carryOnAtReset  = "Your usage limit has reset. Carry on from where you stopped."
	carryOnByOwner  = "The owner started new runs again. Carry on from where you stopped; if the limit is still reached, say so and stop."
)

type LaneReason string

const (
	LaneLogin LaneReason = "login"
	LaneOwner LaneReason = "owner"
	LaneUsage LaneReason = "usage_limit"
)

type LaneView struct {
	Paused    bool
	Reason    LaneReason
	ResumesAt time.Time
	Detail    string
}

type lane struct {
	login       bool
	held        bool
	usageUntil  time.Time
	usageDetail string
	streak      int
}

func (l lane) view(now time.Time) LaneView {
	switch {
	case l.login:
		return LaneView{Paused: true, Reason: LaneLogin, Detail: "the CLI needs a new login"}
	case l.held:
		return LaneView{Paused: true, Reason: LaneOwner}
	case l.usageUntil.After(now):
		return LaneView{Paused: true, Reason: LaneUsage, ResumesAt: l.usageUntil, Detail: l.usageDetail}
	}
	return LaneView{}
}

func (s *Service) ConfirmLogin() {
	s.mu.Lock()
	s.lane.login = false
	s.mu.Unlock()
	s.laneOpened(false)
}

func (s *Service) pauseLane() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lane.login = true
}

func (s *Service) Lane() LaneView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lane.view(s.env.Now())
}

func (s *Service) HoldLane() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lane.held = true
}

func (s *Service) ResumeLane(ctx context.Context) error {
	s.mu.Lock()
	s.lane.held = false
	s.lane.usageUntil = time.Time{}
	s.mu.Unlock()
	s.laneOpened(false)
	return ctx.Err()
}

func (s *Service) limitReached(resetsAt time.Time, detail string) {
	s.mu.Lock()
	now := s.env.Now()
	fresh := !s.lane.usageUntil.After(now)
	if fresh {
		s.limits++
	}
	until := resetsAt
	if until.IsZero() || !until.After(now) {
		if fresh {
			s.lane.streak++
		}
		until = now.Add(backoffFor(s.lane.streak))
	} else {
		s.lane.streak = 0
	}
	if s.settings.ResumeJitter != nil {
		until = until.Add(s.settings.ResumeJitter())
	}
	extended := until.After(s.lane.usageUntil)
	if extended {
		s.lane.usageUntil = until
		s.lane.usageDetail = detail
	}
	s.mu.Unlock()
	if extended {
		s.wg.Go(func() { s.reopenAt(until) })
	}
}

func backoffFor(streak int) time.Duration {
	return min(firstBackoff<<min(max(streak-1, 0), 4), longestBackoff)
}

func (s *Service) reopenAt(at time.Time) {
	select {
	case <-s.env.After(max(at.Sub(s.env.Now()), 0)):
	case <-s.laneStop:
		return
	}
	s.laneOpened(true)
}

func (s *Service) laneOpened(atReset bool) {
	s.mu.Lock()
	if s.lane.login || s.lane.held || s.lane.usageUntil.After(s.env.Now()) {
		s.mu.Unlock()
		return
	}
	s.lane.usageUntil = time.Time{}
	actors := make([]*actor, 0, len(s.runs))
	for _, a := range s.runs {
		actors = append(actors, a)
	}
	s.mu.Unlock()
	text := carryOnByOwner
	if atReset {
		text = carryOnAtReset
	}
	for _, a := range actors {
		a.mail.post(func(a *actor) bool { a.continueAfterLimit(text); return false })
	}
	if s.observer != nil {
		s.observer.LaneOpened()
	}
}

func (s *Service) SettingsChanged(key domain.LiveKey) {
	if observer, ok := s.observer.(CapObserver); ok && key == domain.LiveMaxLive {
		observer.CapChanged()
	}
}

func (s *Service) CanStart(persona domain.PersonaID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.admitLocked(persona, s.kindOf(persona), s.env.Now())
}

func (s *Service) admitLocked(persona domain.PersonaID, kind domain.RuntimeKind, now time.Time) error {
	if s.draining {
		return conflictOf(ErrShuttingDown, "the engine is shutting down")
	}
	if reason := s.refusalFor(kind); reason != "" {
		return classedError{message: "conflict: " + reason, kinds: []error{ErrRuntimeUnusable, ErrLanePaused, domain.ErrConflict}}
	}
	if paused := s.lane.view(now); paused.Paused {
		return conflictOf(ErrLanePaused, "%s", pausedMessage(paused, now.Location()))
	}
	if _, busy := s.personas[persona]; busy {
		return classedError{message: fmt.Sprintf("conflict: %s already has a live run", persona), kinds: []error{ErrPersonaBusy, ErrRunBusy, domain.ErrConflict}}
	}
	if s.replacing[kind] {
		return beingUpdated(kind)
	}
	if limit := s.settings.Live().MaxLive; limit > 0 && len(s.personas) >= limit {
		return conflictOf(ErrRunBusy, "%d runs are already live", len(s.personas))
	}
	return nil
}

type LiveView struct {
	Count    int
	Limit    int
	Personas []domain.PersonaID
	Updating []domain.RuntimeKind
}

func (s *Service) Live() LiveView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return LiveView{Count: len(s.personas), Limit: s.settings.Live().MaxLive, Personas: slices.Sorted(maps.Keys(s.personas)), Updating: slices.Sorted(maps.Keys(s.replacing))}
}

func (s *Service) slot(persona domain.PersonaID) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.env.Now()
	kind := s.kindOf(persona)
	if err := s.admitLocked(persona, kind, now); err != nil {
		return time.Time{}, err
	}
	s.personas[persona] = nil
	s.kinds[persona] = kind
	s.wg.Add(1)
	startAt := now
	if s.nextStart.After(startAt) {
		startAt = s.nextStart
	}
	s.nextStart = startAt.Add(s.settings.StartGap)
	return startAt, nil
}

func pausedMessage(v LaneView, zone *time.Location) string {
	switch v.Reason {
	case LaneUsage:
		return fmt.Sprintf("a usage limit was reached, new runs start again at %s", domain.LocalClock(v.ResumesAt, zone))
	case LaneOwner:
		return "new runs are paused until the owner resumes them"
	}
	return "the lane is paused until the owner confirms a new login"
}

func (s *Service) waitUntil(ctx context.Context, at time.Time) error {
	if wait := at.Sub(s.env.Now()); wait > 0 {
		select {
		case <-s.env.After(wait):
		case <-s.laneStop:
			return conflictOf(ErrShuttingDown, "the engine is shutting down")
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	return nil
}

func (s *Service) RuntimeRefusal() string {
	var first string
	for _, gate := range s.gates() {
		if gate == nil {
			return ""
		}
		reason := gate.Refusal()
		if reason == "" {
			return ""
		}
		first = cmp.Or(first, reason)
	}
	return first
}

func (s *Service) kindOf(persona domain.PersonaID) domain.RuntimeKind {
	if p, err := s.repo.Get(s.ctx, persona); err == nil {
		return p.Runtime()
	}
	return domain.RuntimeClaude
}

func (s *Service) refusalFor(kind domain.RuntimeKind) string {
	provider, ok := s.providerOf(kind)
	if !ok || provider.Gate == nil {
		return ""
	}
	return provider.Gate.Refusal()
}

func (s *Service) lookAgainAtRuntime(cause error) {
	if cause != nil && !errors.Is(cause, ErrStartFailed) {
		return
	}
	for _, gate := range s.gates() {
		if gate != nil {
			gate.Suspect()
		}
	}
}

func (s *Service) compact(ctx context.Context, spec CompactSpec) (CompactResult, error) {
	if reason := s.RuntimeRefusal(); reason != "" {
		return CompactResult{}, fmt.Errorf("%w: %s", ErrRuntimeUnusable, reason)
	}
	return s.runtime.Compact(ctx, spec)
}
