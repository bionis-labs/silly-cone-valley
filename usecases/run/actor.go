package run

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const deltaBuffer = 64

type endMode int

const (
	notEnding endMode = iota
	endingByOwner
	endingAuthFailed
	endingDrain
	endingResumeFailed
)

type actor struct {
	svc              *Service
	persona          domain.PersonaID
	runID            domain.RunID
	workspace        string
	skillSection     string
	hiddenSkills     []string
	knowledgeSection string
	opening          string
	checklist        string
	skillsDir        string
	knowledgeDir     string
	owner            bool
	regular          bool
	inPlace          bool
	forTask          bool
	gateway          []string
	conversationKept bool
	run              domain.Run
	session          Session
	mail             *mailbox
	hub              *deltaHub
	done             chan struct{}
	stopped          chan struct{}
	ending           endMode
	usage            domain.TokenUsage
	context          int
	interrupting     bool
	limited          bool
	carryOnText      string
	waiters          map[domain.ApprovalID]chan approvalResult
	parked           []func(*actor)
	watch            domain.BreakerWatch
	halted           string
	background       atomic.Pointer[[]domain.BackgroundWork]
	tripped          map[tripKey]struct{}
	unanswered       map[string]struct{}
	completed        map[string]struct{}
	answered         chan struct{}
}

func newActor(svc *Service, r domain.Run) *actor {
	return &actor{svc: svc, persona: r.PersonaID(), runID: r.ID(), workspace: r.Workspace().String(), run: r, mail: newMailbox(), hub: newDeltaHub(), done: make(chan struct{}), stopped: make(chan struct{}), waiters: map[domain.ApprovalID]chan approvalResult{}, tripped: map[tripKey]struct{}{}, unanswered: map[string]struct{}{}, completed: map[string]struct{}{}, answered: make(chan struct{})}
}

func (a *actor) attach(session Session) {
	a.session = session
	a.svc.wg.Go(func() { a.loop(session.Events()) })
}

func (a *actor) loop(events <-chan Event) {
	defer a.finish()
	for {
		select {
		case <-a.mail.wake:
			for _, message := range a.mail.take() {
				if message(a) {
					return
				}
			}
		case e, open := <-events:
			if !open && a.ending != notEnding {
				events = nil
				continue
			}
			if !open {
				e = Exited{Code: -1}
			}
			if a.onEvent(e) {
				return
			}
		}
	}
}

func (a *actor) finish() {
	close(a.stopped)
	a.compactIfDue()
	if a.skillsDir != "" {
		a.svc.discardSkills(a.svc.ctx, a.skillsDir)
	}
	a.svc.releaseKnowledge(a.svc.ctx, a)
	a.svc.release(a)
	if observer, ok := a.svc.observer.(FreedObserver); ok {
		observer.PersonaFreed(a.persona)
	}
	a.hub.closeAll()
	close(a.done)
}

func (a *actor) persist(next domain.Run, events ...domain.Event) error {
	err := a.svc.repo.SaveRun(context.WithoutCancel(a.svc.ctx), next, events...)
	if err != nil {
		a.svc.settings.Logger.Error("run: save failed", "run", next.ID().String(), "error", err)
	}
	return err
}

func (a *actor) save(events ...domain.Event) { _ = a.persist(a.run, events...) }

func (a *actor) do(next domain.Run, events []domain.Event, err error) error {
	if err != nil {
		level := slog.LevelWarn
		if errors.Is(err, domain.ErrConflict) {
			level = slog.LevelDebug
		}
		a.svc.settings.Logger.Log(a.svc.ctx, level, "run: transition refused", "run", a.run.ID().String(), "state", string(a.run.State()), "error", err)
		return err
	}
	if err := a.persist(next, events...); err != nil {
		return err
	}
	a.run = next
	a.settle(events)
	a.announceEnd(events)
	return nil
}

func (a *actor) announceEnd(events []domain.Event) {
	if a.svc.observer == nil {
		return
	}
	for _, e := range events {
		switch e := e.(type) {
		case domain.RunEnded:
			a.svc.observer.RunEnded(a.run.ID(), e.Outcome)
		case domain.RunInterrupted:
			if observer, ok := a.svc.observer.(InterruptObserver); ok {
				observer.RunInterrupted(a.run.ID(), e.Reason)
			}
		}
	}
}

func (a *actor) beginEnd(mode endMode) {
	if a.ending != notEnding {
		return
	}
	a.ending = mode
	if observer, ok := a.svc.observer.(EndingObserver); ok {
		observer.RunEnding(a.runID)
	}
	waits := len(a.unanswered) > 0
	a.svc.wg.Go(func() {
		if waits {
			select {
			case <-a.answered:
			case <-a.svc.env.After(a.svc.settings.AnswerGrace):
			}
		}
		info, _ := a.session.Stop(context.WithoutCancel(a.svc.ctx), a.svc.settings.StopGrace)
		a.mail.post(func(a *actor) bool { return a.ended(info) })
	})
}

func (a *actor) ended(info ExitInfo) bool {
	exit := domain.ProcessExit{Code: info.Code, Swept: info.Swept}
	if a.ending == endingAuthFailed {
		a.do(a.run.AuthFailed(exit, a.svc.env.Now()))
		return true
	}
	if a.ending == endingResumeFailed {
		a.do(a.run.Interrupted(a.failedResumeReason(), a.svc.env.Now()))
		return true
	}
	a.do(a.run.Stop(exit, a.svc.env.Now()))
	return true
}

func (a *actor) failedResumeReason() domain.InterruptReason {
	if a.run.State() == domain.RunStateResuming {
		return domain.InterruptResumeFailed
	}
	return domain.InterruptProcessExit
}

func (a *actor) send(ctx context.Context, prompt domain.Prompt, reply chan<- error) bool {
	return a.sendWith(ctx, prompt, "", reply)
}

func (a *actor) sendWith(ctx context.Context, prompt domain.Prompt, trailer string, reply chan<- error) bool {
	if a.ending != notEnding {
		reply <- fmt.Errorf("%w: the run is ending", domain.ErrConflict)
		return false
	}
	if a.regular {
		if err := domain.CheckRegularMessage(prompt.String()); err != nil {
			reply <- err
			return false
		}
	}
	text := prompt.String()
	if trailer != "" {
		text += "\n\n" + trailer
	}
	next, events, err := a.run.OwnerSaid(prompt, a.svc.env.Now())
	if err == nil {
		err = a.session.Send(ctx, text)
	}
	if err == nil {
		a.do(next, events, nil)
		a.newIntent()
	}
	reply <- err
	return false
}

func (a *actor) continueAfterLimit(text string) {
	if !a.limited || a.ending != notEnding || a.run.State() != domain.RunStateLive {
		return
	}
	if a.run.TurnRunning() {
		a.carryOnText = text
		return
	}
	a.carryOnText = ""
	a.limited = false
	if err := a.session.Send(a.svc.ctx, text); err != nil {
		a.svc.settings.Logger.Warn("run: a run cut off by the usage limit could not be told to carry on", "run", a.runID.String(), "error", err)
	}
}

func (a *actor) sendRestartTurn(ctx context.Context, reply chan<- error) bool {
	if a.ending != notEnding {
		reply <- fmt.Errorf("%w: the run is ending", domain.ErrConflict)
		return false
	}
	reply <- a.session.Send(ctx, strings.Join(nonEmpty(restartTurn, a.checklist), "\n\n"))
	return false
}

func (a *actor) openingSections() string {
	return strings.Join(nonEmpty(a.skillSection, a.opening, a.knowledgeSection, a.checklist), "\n\n")
}

func nonEmpty(texts ...string) []string {
	return slices.DeleteFunc(texts, func(text string) bool { return text == "" })
}

const compactTimeout = 3 * time.Minute

const SettleAfter = compactTimeout + time.Minute

func (a *actor) compactIfDue() {
	if a.owner || a.ending != endingByOwner || a.context == 0 || a.svc.settings.CompactTasks == nil || a.svc.compacting.Err() != nil {
		return
	}
	p, err := a.svc.repo.Get(a.svc.ctx, a.persona)
	if err != nil || !a.svc.settings.CompactTasks(p.Role()) || !a.svc.capabilitiesFor(p).Compaction || p.Conversation() != a.run.Session() {
		return
	}
	ctx, cancel := context.WithTimeout(a.svc.compacting, compactTimeout)
	defer cancel()
	result, err := a.svc.compact(ctx, CompactSpec{Kind: p.Runtime(), Session: a.run.Session().String(), Dir: a.workspace, Model: a.run.Model().String(), InPlace: a.inPlace})
	if err != nil {
		a.svc.settings.Logger.Warn("run: the conversation could not be compacted after the task", "run", a.runID.String(), "error", err)
		a.save(a.run.Compacted(domain.CompactionFailed, a.context, err.Error(), a.svc.env.Now()))
		return
	}
	a.save(a.run.Compacted(domain.CompactionDone, result.Before, "after the task", a.svc.env.Now()))
}
