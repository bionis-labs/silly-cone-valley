package pullreview_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullreview"
)

type policy struct{ hostActs, personasAct bool }

func (p policy) HostActs(context.Context) bool    { return p.hostActs }
func (p policy) PersonasAct(context.Context) bool { return p.personasAct }

type host struct {
	reading domain.PullReading
	failure error
	read    []string
	posted  []string
}

func (h *host) ReadPullRequest(_ context.Context, address string) (domain.PullReading, error) {
	h.read = append(h.read, address)
	return h.reading, h.failure
}

func (h *host) ReviewPullRequest(_ context.Context, address string, verdict domain.PullReviewVerdict, body string) error {
	h.posted = append(h.posted, address+" "+string(verdict)+" "+body)
	return h.failure
}

const address = "https://github.com/o/r/pull/7"

func TestRead_NeedsTheHostToBeAllowedToActAndNothingElse(t *testing.T) {
	for name, c := range map[string]struct {
		policy policy
		allow  bool
	}{
		"nothing allowed":       {policy{}, false},
		"only personas act":     {policy{personasAct: true}, false},
		"the host acts":         {policy{hostActs: true}, true},
		"the host and personas": {policy{hostActs: true, personasAct: true}, true},
	} {
		t.Run(name, func(t *testing.T) {
			h := &host{reading: domain.PullReading{Title: "Fix login"}}

			reading, err := pullreview.New(c.policy, h).Read(t.Context(), address)

			if c.allow {
				require.NoError(t, err)
				require.Equal(t, "Fix login", reading.Title)
				require.Equal(t, []string{address}, h.read)
				return
			}
			require.ErrorIs(t, err, domain.ErrConflict)
			require.ErrorContains(t, err, "The owner has not let the host act on their pull requests yet. Tell the owner what you found and ask them instead; they can allow it in the pull request watch settings.")
			require.Empty(t, h.read)
		})
	}
}

func TestReview_NeedsPersonasToBeAllowedToActAndTheHostSettingDoesNotMatter(t *testing.T) {
	for name, c := range map[string]struct {
		policy policy
		allow  bool
	}{
		"nothing allowed":       {policy{}, false},
		"only the host acts":    {policy{hostActs: true}, false},
		"only personas act":     {policy{personasAct: true}, true},
		"the host and personas": {policy{hostActs: true, personasAct: true}, true},
	} {
		t.Run(name, func(t *testing.T) {
			h := &host{}

			err := pullreview.New(c.policy, h).Review(t.Context(), address, domain.PullReviewRequestChanges, "Add a test.")

			if c.allow {
				require.NoError(t, err)
				require.Equal(t, []string{address + " request_changes Add a test."}, h.posted)
				return
			}
			require.ErrorIs(t, err, domain.ErrConflict)
			require.ErrorContains(t, err, "The owner has not let personas post on pull requests without asking. Put the review to the owner with owner_ask, with the review text in your question, and let them decide; they can allow it in the pull request watch settings.")
			require.Empty(t, h.posted)
		})
	}
}

func TestFailuresOfTheHostComeBackAsRefusalsAndInvalidInputStaysInvalid(t *testing.T) {
	allowed := policy{hostActs: true, personasAct: true}

	h := &host{failure: errors.New("gh pr review: GraphQL: Can not approve your own pull request")}
	err := pullreview.New(allowed, h).Review(t.Context(), address, domain.PullReviewApprove, "")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "Can not approve your own pull request")

	_, err = pullreview.New(allowed, &host{failure: errors.New("no network")}).Read(t.Context(), address)
	require.ErrorIs(t, err, domain.ErrConflict)

	_, bad := domain.ParsePullReviewBody(domain.PullReviewComment, "")
	err = pullreview.New(allowed, &host{failure: bad}).Review(t.Context(), address, domain.PullReviewComment, "")
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.NotErrorIs(t, err, domain.ErrConflict)
}
