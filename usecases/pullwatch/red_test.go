package pullwatch_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

const address = "https://github.com/bionis-labs/scv/pull/7"

type ledger struct{ kept domain.PullFixes }

func (l *ledger) LoadFixes(context.Context) (domain.PullFixes, error) {
	return maps.Clone(l.kept), nil
}

func (l *ledger) SaveFixes(_ context.Context, f domain.PullFixes) error {
	l.kept = maps.Clone(f)
	return nil
}

type inWork struct{ addresses []string }

func (w *inWork) PullRequestsInWork(context.Context) ([]string, error) {
	return slices.Clone(w.addresses), nil
}

func red(head string) domain.PullSight {
	return pull(func(p *domain.PullSight) { p.Checks, p.Head = domain.ChecksFailing, head })
}

func pending(head string) domain.PullSight {
	return pull(func(p *domain.PullSight) { p.Checks, p.Head = domain.ChecksPending, head })
}

func polls(t *testing.T, svc *pullwatch.Service, n int) {
	t.Helper()
	for range n {
		require.NoError(t, svc.Poll(t.Context()))
	}
}

func submitted(context.Context) error { return nil }

func kinds(t *testing.T, svc *pullwatch.Service) []domain.PullEventKind {
	t.Helper()
	status, err := svc.Status(t.Context())
	require.NoError(t, err)
	var got []domain.PullEventKind
	for _, e := range slices.Backward(status.Events) {
		got = append(got, e.Kind)
	}
	return got
}

func TestPoll_APullRequestAlreadyRedIsNewsOncePerHeadCommitAcrossRestarts(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true}, observe(red("c1")), observe(pending("c1")), observe(red("c1")))
	polls(t, f.svc, 3)
	require.Len(t, f.host.said(), 1)
	require.Contains(t, f.host.said()[0], "the checks failed on: bionis-labs/scv#7")

	again := pullwatch.New(f.store, &scripted{seen: []pullwatch.Observation{observe(red("c1")), observe(red("c2"))}}, f.host, env{f.tick}).WithWork(f.work)
	polls(t, again, 1)
	require.Len(t, f.host.said(), 1)
	polls(t, again, 1)
	require.Len(t, f.host.said(), 2)
}

func TestPoll_ARedPullRequestABusyHostWasNotToldAboutIsToldAfterARestartAndOnlyOnce(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true}, observe(red("c1")))
	f.host.busy = true
	polls(t, f.svc, 3)
	require.Equal(t, []domain.PullEventKind{domain.EventChecksFailed}, kinds(t, f.svc))

	f.host.busy = false
	again := pullwatch.New(f.store, &scripted{seen: []pullwatch.Observation{observe(red("c1"))}}, f.host, env{f.tick}).WithWork(f.work)
	polls(t, again, 2)
	require.Len(t, f.host.said(), 1)
}

func TestPoll_NothingIsSaidAboutARedPullRequestAGoalWorksOnOrSomeoneElseOpened(t *testing.T) {
	t.Parallel()
	theirs := pull(func(p *domain.PullSight) {
		p.Checks, p.Author, p.ReviewRequested = domain.ChecksFailing, "dani", false
	})
	f := start(t, pullwatch.Settings{Watch: true}, observe(theirs))
	polls(t, f.svc, 2)
	require.Empty(t, f.host.said())

	f = start(t, pullwatch.Settings{Watch: true}, observe(red("c1")))
	f.work.addresses = []string{address}
	polls(t, f.svc, 2)
	require.Empty(t, f.host.said())
}

func TestHostFix_TwoTriesThenRedSaysSoOnceAndRefusesTheHost(t *testing.T) {
	t.Parallel()
	green := pull(func(p *domain.PullSight) { p.Head = "c9" })
	f := start(t, pullwatch.Settings{Watch: true, HostActs: true}, observe(red("c1")), observe(red("c2")), observe(red("c3")), observe(red("c4")), observe(green), observe(red("c5")))
	polls(t, f.svc, 1)
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted))
	polls(t, f.svc, 1)
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted))
	polls(t, f.svc, 2)

	require.Equal(t, []domain.PullEventKind{domain.EventChecksFailed, domain.EventChecksFailed, domain.EventFixesSpent}, kinds(t, f.svc))
	last := f.host.said()[len(f.host.said())-1]
	require.Contains(t, last, "two fixes did not turn the checks green on: bionis-labs/scv#7")
	require.Contains(t, last, "start no more work on it")
	require.NotContains(t, last, "the checks failed on")
	called := false
	err := f.svc.HostFix(t.Context(), address, false, func(context.Context) error { called = true; return nil })
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Two fixes did not turn the checks green on bionis-labs/scv#7")
	require.False(t, called)

	polls(t, f.svc, 1)
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted), "a fix on a green pull request is never refused")
	require.Zero(t, f.store.kept[address].Tries, "and it is no try")
	polls(t, f.svc, 1)
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted))
}

func TestHostFix_AFixThatWasRefusedIsNoTry(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true, HostActs: true}, observe(red("c1")))
	polls(t, f.svc, 1)
	refused := errors.New("already in work")
	require.ErrorIs(t, f.svc.HostFix(t.Context(), address, false, func(context.Context) error { return refused }), refused)
	require.ErrorIs(t, f.svc.OwnerFix(t.Context(), address, func(context.Context) error { return refused }), refused)
	require.Zero(t, f.store.kept[address].Tries)
}

func TestOwnerFix_StartsTheCountAgain(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true, HostActs: true}, observe(red("c1")))
	f.store.kept = domain.PullFixes{address: {Tries: 2, Spent: true, Told: "c1"}}
	polls(t, f.svc, 1)
	require.NoError(t, f.svc.OwnerFix(t.Context(), address, submitted))
	require.Equal(t, domain.PullFix{Tries: 1, Told: "c1"}, f.store.kept[address])
}

func TestStatus_RedListsTheOwnersRedPullRequestsThatWaitForTheOwner(t *testing.T) {
	t.Parallel()
	fork := pull(func(p *domain.PullSight) { p.Checks, p.Fork = domain.ChecksFailing, true })
	theirs := pull(func(p *domain.PullSight) { p.Checks, p.Author = domain.ChecksFailing, "dani" })
	cases := map[string]struct {
		settings pullwatch.Settings
		pull     domain.PullSight
		tries    int
		working  bool
		want     string
	}{
		"host off":             {pullwatch.Settings{Watch: true}, red("c1"), 0, false, domain.RedHostOff},
		"host on, tries left":  {pullwatch.Settings{Watch: true, HostActs: true}, red("c1"), 1, false, ""},
		"tries spent":          {pullwatch.Settings{Watch: true, HostActs: true}, red("c1"), 2, false, domain.RedTriesSpent},
		"tries spent host off": {pullwatch.Settings{Watch: true}, red("c1"), 2, false, domain.RedTriesSpent},
		"goal in progress":     {pullwatch.Settings{Watch: true}, red("c1"), 2, true, ""},
		"green":                {pullwatch.Settings{Watch: true}, pull(nil), 0, false, ""},
		"from a fork":          {pullwatch.Settings{Watch: true}, fork, 0, false, ""},
		"someone else's":       {pullwatch.Settings{Watch: true}, theirs, 0, false, ""},
		"watch off":            {pullwatch.Settings{}, red("c1"), 0, false, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := start(t, c.settings, observe(c.pull))
			f.store.kept = domain.PullFixes{address: {Tries: c.tries}}
			if c.working {
				f.work.addresses = []string{address}
			}
			polls(t, f.svc, 1)
			status, err := f.svc.Status(t.Context())
			require.NoError(t, err)
			require.NotNil(t, status.Red)
			if c.want == "" {
				require.Empty(t, status.Red)
				return
			}
			require.Equal(t, []domain.RedPull{{Ref: c.pull.Ref, Address: address, Title: "Add it", Tries: c.tries, Reason: c.want}}, status.Red)
		})
	}
}

type hooked struct {
	*scripted
	during func()
}

func (h *hooked) Observe(ctx context.Context) (pullwatch.Observation, error) {
	if h.during != nil {
		h.during()
	}
	return h.scripted.Observe(ctx)
}

func TestPoll_AFixThatShipsDuringALookIsNotJudgedByThatLook(t *testing.T) {
	t.Parallel()
	source := &hooked{scripted: &scripted{seen: []pullwatch.Observation{observe(red("c2")), observe(red("c3"))}}}
	store := &memory{settings: pullwatch.Settings{Watch: true, HostActs: true}, set: true}
	store.kept = domain.PullFixes{address: {Tries: 2, Told: "c2"}}
	work := &inWork{addresses: []string{address}}
	told := &host{}
	svc := pullwatch.New(store, source, told, env{}).WithWork(work)
	source.during = func() { work.addresses = nil }

	polls(t, svc, 1)

	require.Empty(t, told.said())
	source.during = nil
	polls(t, svc, 1)
	require.Equal(t, []domain.PullEventKind{domain.EventFixesSpent}, kinds(t, svc))
}

func TestStatus_APullRequestInWorkAtTheStartOfTheLastLookStaysOffTheCardsUntilTheNextLook(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{Watch: true}, observe(red("c1")))
	f.work.addresses = []string{address}
	polls(t, f.svc, 1)
	f.work.addresses = nil

	status, err := f.svc.Status(t.Context())
	require.NoError(t, err)
	require.Empty(t, status.Red)

	polls(t, f.svc, 1)
	status, err = f.svc.Status(t.Context())
	require.NoError(t, err)
	require.Len(t, status.Red, 1)
}

func TestHostFix_TheLetterCaseOfTheAddressDoesNotGetRoundTheLimit(t *testing.T) {
	t.Parallel()
	const other = "https://github.com/Bionis-Labs/SCV/pull/7"
	f := start(t, pullwatch.Settings{Watch: true, HostActs: true}, observe(red("c1")))
	polls(t, f.svc, 1)
	require.NoError(t, f.svc.HostFix(t.Context(), other, false, submitted))
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted))
	require.ErrorIs(t, f.svc.HostFix(t.Context(), other, false, submitted), domain.ErrConflict)
	require.Len(t, f.store.kept, 1)

	f.work.addresses = []string{other}
	status, err := f.svc.Status(t.Context())
	require.NoError(t, err)
	require.Empty(t, status.Red)
}

func TestHostFix_APullRequestTheWatchHasNotSeenIsCountedAndRefusedByTheChecksJustRead(t *testing.T) {
	t.Parallel()
	f := start(t, pullwatch.Settings{HostActs: true})
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted))
	require.Zero(t, f.store.kept[address].Tries)
	require.NoError(t, f.svc.HostFix(t.Context(), address, true, submitted))
	require.NoError(t, f.svc.HostFix(t.Context(), address, true, submitted))

	err := f.svc.HostFix(t.Context(), address, true, submitted)

	require.ErrorContains(t, err, "Two fixes did not turn the checks green on bionis-labs/scv#7")
	require.NoError(t, f.svc.HostFix(t.Context(), address, false, submitted))
}
