package pullwatch_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

const me = "zhad"

type memory struct {
	ledger
	settings pullwatch.Settings
	set      bool
}

func (m *memory) Load(context.Context) (pullwatch.Settings, bool, error) {
	return m.settings, m.set, nil
}

func (m *memory) Save(_ context.Context, s pullwatch.Settings) error {
	m.settings, m.set = s, true
	return nil
}

type scripted struct {
	mu    sync.Mutex
	seen  []pullwatch.Observation
	calls int
	fail  error
}

func (s *scripted) Observe(context.Context) (pullwatch.Observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.fail != nil {
		return pullwatch.Observation{}, s.fail
	}
	return s.seen[min(s.calls, len(s.seen))-1], nil
}

func (s *scripted) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

type host struct {
	mu     sync.Mutex
	busy   bool
	spoken []string
}

func (h *host) Tell(_ context.Context, text string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.busy {
		return false, nil
	}
	h.spoken = append(h.spoken, text)
	return true, nil
}

func (h *host) said() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.spoken...)
}

type env struct{ tick chan time.Time }

func (e env) Now() time.Time                       { return time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC) }
func (e env) After(time.Duration) <-chan time.Time { return e.tick }

func pull(edit func(*domain.PullSight)) domain.PullSight {
	p := domain.PullSight{Ref: domain.PullRef{Repo: "bionis-labs/scv", Number: 7}, Title: "Add it", Address: "https://github.com/bionis-labs/scv/pull/7", Author: me, Head: "c1", State: domain.PullOpen, Checks: domain.ChecksPassing}
	if edit != nil {
		edit(&p)
	}
	return p
}

func observe(pulls ...domain.PullSight) pullwatch.Observation {
	return pullwatch.Observation{Login: me, Pulls: pulls}
}

type fixture struct {
	svc    *pullwatch.Service
	source *scripted
	host   *host
	store  *memory
	work   *inWork
	tick   chan time.Time
}

func start(t *testing.T, settings pullwatch.Settings, seen ...pullwatch.Observation) fixture {
	t.Helper()
	f := fixture{work: &inWork{}, source: &scripted{seen: seen}, host: &host{}, store: &memory{settings: settings, set: true}, tick: make(chan time.Time)}
	f.svc = pullwatch.New(f.store, f.source, f.host, env{f.tick}).WithWork(f.work)
	return f
}

func TestPoll_TheFirstLookOfAGreenPullRequestOnlySetsTheBaselineAndTellsNobody(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true}, observe(pull(nil)))
	require.NoError(t, f.svc.Poll(t.Context()))
	require.Empty(t, f.host.said())
	status, err := f.svc.Status(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, status.Open)
	require.Equal(t, me, status.Login)
	require.Empty(t, status.Events)
}

func TestPoll_AChangeAfterTheBaselineReachesTheHostAndTheLog(t *testing.T) {
	t.Parallel()
	red := pull(func(p *domain.PullSight) { p.Checks = domain.ChecksFailing })
	f := start(t, pullwatch.Settings{Watch: true}, observe(pull(nil)), observe(red))
	require.NoError(t, f.svc.Poll(t.Context()))
	require.NoError(t, f.svc.Poll(t.Context()))
	said := f.host.said()
	require.Len(t, said, 1)
	require.Contains(t, said[0], "the checks failed on: bionis-labs/scv#7")
	require.Contains(t, said[0], "Do not start any work")
	status, _ := f.svc.Status(t.Context())
	require.Len(t, status.Events, 1)
	require.True(t, status.Events[0].Told)
	require.Equal(t, domain.EventChecksFailed, status.Events[0].Kind)
}

func TestPoll_ABusyHostIsToldOnTheNextLookAndOnlyOnce(t *testing.T) {
	t.Parallel()
	red := pull(func(p *domain.PullSight) { p.Checks = domain.ChecksFailing })
	f := start(t, pullwatch.Settings{Watch: true}, observe(pull(nil)), observe(red), observe(red))
	f.host.busy = true
	require.NoError(t, f.svc.Poll(t.Context()))
	require.NoError(t, f.svc.Poll(t.Context()))
	require.Empty(t, f.host.said())
	f.host.mu.Lock()
	f.host.busy = false
	f.host.mu.Unlock()
	require.NoError(t, f.svc.Poll(t.Context()))
	require.Len(t, f.host.said(), 1)
	require.NoError(t, f.svc.Poll(t.Context()))
	require.Len(t, f.host.said(), 1)
}

func TestPoll_TheOwnersChoiceOfAutonomyIsInTheBriefing(t *testing.T) {
	t.Parallel()
	red := pull(func(p *domain.PullSight) { p.Checks = domain.ChecksFailing })
	f := start(t, pullwatch.Settings{Watch: true, HostActs: true, PersonasAct: true}, observe(pull(nil)), observe(red))
	require.NoError(t, f.svc.Poll(t.Context()))
	require.NoError(t, f.svc.Poll(t.Context()))
	said := f.host.said()
	require.Len(t, said, 1)
	require.Contains(t, said[0], "lets you act on this yourself")
	require.Contains(t, said[0], "personas act on their pull requests without asking")
	require.Contains(t, said[0], "pull_request_work")
	require.Contains(t, said[0], "pushed to the pull request by the engine")
	require.NotContains(t, said[0], "Do not start any work")
}

func TestBriefing_TheToolIsOfferedOnlyWhereTheOwnerLetsTheHostActAndTheEngineOnlyPushesWhereThePersonasMayAct(t *testing.T) {
	t.Parallel()
	events := []domain.PullEvent{{Kind: domain.EventChecksFailed, Pull: pull(nil)}}
	cases := []struct {
		settings           pullwatch.Settings
		tool, push, refuse bool
	}{
		{pullwatch.Settings{Watch: true}, false, false, true},
		{pullwatch.Settings{Watch: true, HostActs: true}, true, false, false},
		{pullwatch.Settings{Watch: true, PersonasAct: true}, false, true, true},
		{pullwatch.Settings{Watch: true, HostActs: true, PersonasAct: true}, true, true, false},
	}
	for _, c := range cases {
		text := pullwatch.Briefing(events, c.settings)
		known, _ := domain.EngineMessageOf(text)
		require.Equal(t, domain.EngineBriefing, known.Kind, text)
		require.Equal(t, c.tool, strings.Contains(text, "pull_request_work"), text)
		require.Equal(t, c.push, strings.Contains(text, "pushed to the pull request by the engine"), text)
		require.Equal(t, c.refuse, strings.Contains(text, "Do not start any work"), text)
	}
}

func TestBriefing_ReviewsAreReadWhereTheHostMayActAndPostedOnlyWherePersonasMayAct(t *testing.T) {
	t.Parallel()
	events := []domain.PullEvent{{Kind: domain.EventChecksFailed, Pull: pull(nil)}}
	cases := []struct {
		settings   pullwatch.Settings
		read, post bool
		propose    bool
	}{
		{pullwatch.Settings{Watch: true}, false, false, false},
		{pullwatch.Settings{Watch: true, PersonasAct: true}, false, false, false},
		{pullwatch.Settings{Watch: true, HostActs: true}, true, false, true},
		{pullwatch.Settings{Watch: true, HostActs: true, PersonasAct: true}, true, true, false},
	}
	for _, c := range cases {
		text := pullwatch.Briefing(events, c.settings)
		require.Equal(t, c.read, strings.Contains(text, "pull_request_read"), text)
		require.Equal(t, c.post, strings.Contains(text, "pull_request_review"), text)
		require.Equal(t, c.post, strings.Contains(text, "Approve only when the checks are green and you have read the whole diff"), text)
		require.Equal(t, c.propose, strings.Contains(text, "owner_ask"), text)
	}
}

func TestPoll_WatchingOffDoesNotLookAtGitHubAndForgetsTheBaseline(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{}, observe(pull(nil)))
	require.NoError(t, f.svc.Poll(t.Context()))
	require.Zero(t, f.source.count())
	_, err := f.svc.Configure(t.Context(), pullwatch.Settings{Watch: true, Delivery: domain.StageDraftPR})
	require.NoError(t, err)
	require.NoError(t, f.svc.Poll(t.Context()))
	require.Equal(t, 1, f.source.count())
}

func TestPoll_AFailedLookIsKeptAsTheFailureUntilTheNextGoodOne(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true}, observe(pull(nil)))
	f.source.fail = errors.New("gh is not logged in")
	require.Error(t, f.svc.Poll(t.Context()))
	status, _ := f.svc.Status(t.Context())
	require.Equal(t, "gh is not logged in", status.Failure)
	f.source.fail = nil
	require.NoError(t, f.svc.Poll(t.Context()))
	status, _ = f.svc.Status(t.Context())
	require.Empty(t, status.Failure)
}

func TestStart_TheLoopLooksAgainEveryTickAndStopsOnClose(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true}, observe(pull(nil)))
	f.svc.Start()
	eventually.Until(t, func() bool { return f.source.count() == 1 }, 5*time.Second, time.Millisecond)
	f.tick <- time.Time{}
	eventually.Until(t, func() bool { return f.source.count() == 2 }, 5*time.Second, time.Millisecond)
	f.svc.Close()
	f.svc.Close()
}

func TestFresh_OnlyWhatHappenedInTheLastTenMinutesCountsAndTheFirstLookGivesNothing(t *testing.T) {
	t.Parallel()
	clock := fakeclock.New(time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC))
	source := &scripted{seen: []pullwatch.Observation{observe(pull(func(p *domain.PullSight) { p.Checks = domain.ChecksPending })), observe(pull(nil)), observe(pull(func(p *domain.PullSight) { p.Checks = domain.ChecksFailing }))}}
	svc := pullwatch.New(&memory{settings: pullwatch.Settings{Watch: true}, set: true}, source, &host{}, clock)

	require.NoError(t, svc.Poll(t.Context()))
	require.Empty(t, svc.Fresh(), "a baseline is not news")

	clock.Advance(2 * time.Minute)
	require.NoError(t, svc.Poll(t.Context()))
	passed := svc.Fresh()
	require.Len(t, passed, 1)
	require.Equal(t, domain.EventChecksPassed, passed[0].Kind)
	require.Equal(t, "github:checks_passed:https://github.com/bionis-labs/scv/pull/7:"+strconv.FormatInt(clock.Now().Unix(), 10), passed[0].Key())

	clock.Advance(2 * time.Minute)
	require.NoError(t, svc.Poll(t.Context()))
	require.Len(t, svc.Fresh(), 2)

	clock.Advance(pullwatch.FreshFor - time.Minute)
	fresh := svc.Fresh()
	require.Len(t, fresh, 1, "the first event is now older than the window")
	require.Equal(t, domain.EventChecksFailed, fresh[0].Kind)

	clock.Advance(time.Minute)
	require.Empty(t, svc.Fresh())
	status, _ := svc.Status(t.Context())
	require.Len(t, status.Events, 2, "the log keeps what the window lets go")
}

func TestDelivery_IsADraftPullRequestUntilTheOwnerChoosesAnotherStopAndNeverMerged(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{}, observe(pull(nil)))
	require.Equal(t, domain.StageDraftPR, f.svc.DeliveryTarget(t.Context()))

	_, err := f.svc.Configure(t.Context(), pullwatch.Settings{Delivery: domain.StageLocal})
	require.NoError(t, err)
	require.Equal(t, domain.StageLocal, f.svc.DeliveryTarget(t.Context()))

	for _, bad := range []domain.DeliveryStage{domain.StageMerged, "elsewhere", ""} {
		_, err := f.svc.Configure(t.Context(), pullwatch.Settings{Delivery: bad})
		require.ErrorIs(t, err, domain.ErrInvalid, string(bad))
	}
	require.Equal(t, domain.StageLocal, f.svc.DeliveryTarget(t.Context()), "a refused choice changes nothing")
}
