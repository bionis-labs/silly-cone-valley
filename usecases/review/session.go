package review

import (
	"fmt"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type diffKey struct {
	task   domain.TaskID
	root   domain.RootID
	commit domain.GitHash
}

type session struct {
	req        Request
	places     []Place
	dirs       map[domain.RootID]string
	roots      []domain.RootPlace
	categories []string
	verdict    chan struct{}
	ended      chan struct{}
	endOnce    sync.Once
	mu         sync.Mutex
	diffs      map[diffKey]task.Diff
	review     domain.Review
	accepted   bool
	sealed     bool
	stopped    bool
	breaker    string
	research   researchCheck
	persona    domain.PersonaID
}

func newSession(req Request) *session {
	return &session{
		req: req, places: req.places(), dirs: map[domain.RootID]string{}, categories: req.Gate.Categories(), verdict: make(chan struct{}), ended: make(chan struct{}), diffs: map[diffKey]task.Diff{},
	}
}

func (l *session) accept(review domain.Review) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.accepted:
		return fmt.Errorf("%w: a verdict was already accepted for this review, there is no second one", domain.ErrConflict)
	case l.sealed:
		return fmt.Errorf("%w: this review is closed", domain.ErrConflict)
	}
	l.review, l.accepted = review, true
	close(l.verdict)
	return nil
}

func (l *session) alreadyAccepted() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.accepted {
		return fmt.Errorf("%w: a verdict was already accepted for this review, there is no second one", domain.ErrConflict)
	}
	return nil
}

func (l *session) seal() (domain.Review, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sealed = true
	return l.review, l.accepted
}

func (l *session) end() { l.endOnce.Do(func() { close(l.ended) }) }

func (l *session) startedBy(persona domain.PersonaID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.persona = persona
}

func (l *session) reviewer() domain.PersonaID {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.persona
}

func (l *session) fresh() *session {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := newSession(l.req)
	next.places, next.dirs, next.roots, next.research, next.persona = l.places, l.dirs, l.roots, l.research, l.persona
	return next
}

func (l *session) processStopped() {
	l.mu.Lock()
	l.stopped = true
	l.mu.Unlock()
	l.end()
}

func (l *session) markBreaker(reason string) {
	l.mu.Lock()
	l.breaker = reason
	l.mu.Unlock()
}

func (l *session) stoppedByBreaker() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.breaker
}

func (l *session) lostItsProcess() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopped
}

func (l *session) cachedDiff(key diffKey) (task.Diff, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	diff, ok := l.diffs[key]
	return diff, ok
}

func (l *session) keepDiff(key diffKey, diff task.Diff) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.diffs[key] = diff
}
