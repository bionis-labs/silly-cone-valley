package schedule_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

type fakeAsks struct {
	mu   sync.Mutex
	open []domain.Ask
	err  error
}

func (f *fakeAsks) Holds(context.Context) (domain.AskHolds, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return domain.HoldsOf(f.open), f.err
}

func (f *fakeAsks) ask(t *testing.T, task domain.TaskID, blocking bool) {
	t.Helper()
	in := domain.AskInput{Kind: domain.AskQuestion, Blocking: blocking, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Database", Question: "Which one?", Recommended: []string{"SQLite"},
		Options: []domain.AskOption{{Label: "SQLite", Description: "One file."}, {Label: "Postgres", Description: "A server."}},
	}}}}
	a, _, err := domain.OpenAsk(domain.AskID(uid(900+len(f.open))), domain.AskOrigin{Persona: "dinesh", Run: "run-1", In: domain.AskedInTask, Task: task}, in, time.Now())
	require.NoError(t, err)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open = append(f.open, a)
}

func (f *fakeAsks) answerAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open = nil
}

func TestAsks_ABlockingQuestionFromATaskHoldsItUntilItIsAnsweredAndIsAWaitNotANeed(t *testing.T) {
	r := newRig(t)
	asks := &fakeAsks{}
	r.svc.WithAsks(asks)
	a := r.goalTask("a")
	asks.ask(t, a, true)
	r.svc.Start()
	r.idle()

	require.Empty(t, r.starter.started())
	require.Equal(t, schedule.Reason{Text: schedule.WaitingForAnswer}, r.svc.Reasons(t.Context())[a])

	asks.answerAll()
	r.svc.Kick()
	r.awaitStarted(1)
	require.Equal(t, a.String(), r.started()[0])
}

func TestAsks_AQuestionThatDoesNotBlockHoldsNothing(t *testing.T) {
	r := newRig(t)
	asks := &fakeAsks{}
	r.svc.WithAsks(asks)
	a := r.goalTask("a")
	asks.ask(t, a, false)
	r.svc.Start()

	r.awaitStarted(1)
	require.Equal(t, a.String(), r.started()[0])
}

func TestAsks_OpenQuestionsThatCannotBeReadStartNothing(t *testing.T) {
	r := newRig(t)
	r.svc.WithAsks(&fakeAsks{err: errors.New("disk")})
	a := r.goalTask("a")
	r.svc.Start()
	r.idle()

	require.Empty(t, r.starter.started())
	require.Equal(t, "the open questions could not be read, trying again", r.svc.Reasons(t.Context())[a].Text)
}
