package bridges

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

type fixedPullSettings struct {
	settings pullwatch.Settings
	err      error
	fixes    domain.PullFixes
}

func (f fixedPullSettings) LoadFixes(context.Context) (domain.PullFixes, error) {
	return f.fixes, nil
}

func (fixedPullSettings) SaveFixes(context.Context, domain.PullFixes) error { return nil }

func (f fixedPullSettings) Load(context.Context) (pullwatch.Settings, bool, error) {
	return f.settings, true, f.err
}

func (f fixedPullSettings) Save(context.Context, pullwatch.Settings) error { return nil }

func policyOf(settings pullwatch.Settings, err error) pullPolicy {
	return pullPolicy{watch: pullwatch.New(fixedPullSettings{settings: settings, err: err}, nil, nil, nil)}
}

func TestPullPolicy_EachChoiceOfTheOwnerOpensOnlyItsOwnDoor(t *testing.T) {
	for name, c := range map[string]struct {
		settings pullwatch.Settings
		host     bool
		ship     bool
	}{
		"nothing":      {pullwatch.Settings{Watch: true}, false, false},
		"host acts":    {pullwatch.Settings{Watch: true, HostActs: true}, true, false},
		"personas act": {pullwatch.Settings{Watch: true, PersonasAct: true}, false, true},
		"both":         {pullwatch.Settings{Watch: true, HostActs: true, PersonasAct: true}, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			policy := policyOf(c.settings, nil)

			require.Equal(t, c.host, policy.HostActs(t.Context()))
			require.Equal(t, c.ship, policy.ShipPullRequestWork(t.Context()))
			require.Equal(t, c.ship, policy.PersonasAct(t.Context()))
		})
	}
}

func TestPullPolicy_SettingsThatCannotBeReadAllowNothing(t *testing.T) {
	policy := policyOf(pullwatch.Settings{HostActs: true, PersonasAct: true}, errors.New("the file is gone"))

	require.False(t, policy.HostActs(t.Context()))
	require.False(t, policy.ShipPullRequestWork(t.Context()))
	require.False(t, policy.PersonasAct(t.Context()))
}

type redSource struct{ pull domain.PullSight }

func (r redSource) Observe(context.Context) (pullwatch.Observation, error) {
	return pullwatch.Observation{Login: "me", Pulls: []domain.PullSight{r.pull}}, nil
}

func TestPullWorker_TheHostIsRefusedOnceTheTriesAreSpent(t *testing.T) {
	const address = "https://github.com/o/r/pull/12"
	pull := domain.PullSight{Ref: domain.PullRef{Repo: "o/r", Number: 12}, Address: address, Author: "me", State: domain.PullOpen, Checks: domain.ChecksFailing, Head: "c1"}
	store := fixedPullSettings{settings: pullwatch.Settings{Watch: true}, fixes: domain.PullFixes{address: {Tries: domain.MaxFixTries, Spent: true}}}
	watch := pullwatch.New(store, redSource{pull}, nil, stillWatch{})
	require.NoError(t, watch.Poll(t.Context()))

	_, err := pullWorker{goals: &goal.Service{}, watch: watch}.SubmitOnPullRequest(t.Context(), address, "Fix it.")

	require.ErrorContains(t, err, "Two fixes did not turn the checks green on o/r#12")
}

type stillWatch struct{}

func (stillWatch) Now() time.Time                       { return time.Unix(0, 0) }
func (stillWatch) After(time.Duration) <-chan time.Time { return nil }
