package mcpgateway_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type stubPullReviewer struct {
	failure error
	read    []string
	posted  []string
}

func (r *stubPullReviewer) Read(_ context.Context, address string) (domain.PullReading, error) {
	r.read = append(r.read, address)
	if r.failure != nil {
		return domain.PullReading{}, r.failure
	}
	return domain.PullReading{Address: address, Title: "Fix login", State: domain.PullOpen, Diff: "+new"}, nil
}

func (r *stubPullReviewer) Review(_ context.Context, address string, verdict domain.PullReviewVerdict, body string) error {
	if r.failure != nil {
		return r.failure
	}
	r.posted = append(r.posted, address+" "+string(verdict)+" "+body)
	return nil
}

var _ mcpgateway.PullReviewer = (*stubPullReviewer)(nil)

const pullAddress = "https://github.com/o/r/pull/12"

func TestPullReviewTools_OnlyTheHostGetsThemAndOnlyOnceTheEngineHasSomethingToCallThrough(t *testing.T) {
	box, client, _ := toolboxRig(t)

	for name, c := range map[string]struct {
		agent    func() thread.Agent
		reviewer bool
		want     bool
	}{
		"host":                  {func() thread.Agent { return &pullPersona{host: true} }, true, true},
		"another persona":       {func() thread.Agent { return &pullPersona{host: false} }, true, false},
		"an agent with no role": {func() thread.Agent { return &stubPersona{} }, true, false},
		"nothing wired":         {func() thread.Agent { return &pullPersona{host: true} }, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			if c.reviewer {
				box.WithPullReview(&stubPullReviewer{})
			} else {
				box.WithPullReview(nil)
			}
			access, err := box.OpenPersona(t.Context(), domain.RunID("run-"+name), c.agent())

			require.NoError(t, err)
			names := toolNames(t, client, tokenOf(t, access))
			require.Equal(t, c.want, contains(names, "pull_request_read"))
			require.Equal(t, c.want, contains(names, "pull_request_review"))
		})
	}
}

func openedAsHost(t *testing.T, reviewer *stubPullReviewer) func(tool, args string) (string, bool) {
	t.Helper()
	box, client, _ := toolboxRig(t)
	box.WithPullReview(reviewer)
	access, err := box.OpenPersona(t.Context(), "run-1", &pullPersona{host: true})
	require.NoError(t, err)
	token := tokenOf(t, access)
	return func(tool, args string) (string, bool) {
		_, body := call(client, token, tool, args)
		return resultText(t, body)
	}
}

func TestPullRequestRead_ReturnsTheReadingAsText(t *testing.T) {
	reviewer := &stubPullReviewer{}
	run := openedAsHost(t, reviewer)

	text, isError := run("pull_request_read", `{"address":"`+pullAddress+`"}`)

	require.False(t, isError, text)
	require.Contains(t, text, "Title: Fix login")
	require.Contains(t, text, "+new")
	require.Equal(t, []string{pullAddress}, reviewer.read)
}

func TestPullRequestReview_PostsTheVerdictAndSaysWhatWasPosted(t *testing.T) {
	reviewer := &stubPullReviewer{}
	run := openedAsHost(t, reviewer)

	text, isError := run("pull_request_review", `{"address":"`+pullAddress+`","verdict":"request_changes","body":"Add a test."}`)

	require.False(t, isError, text)
	require.Equal(t, "Posted a request_changes review on "+pullAddress+".", text)
	require.Equal(t, []string{pullAddress + " request_changes Add a test."}, reviewer.posted)
}

func TestPullRequestTools_ARefusalOfTheEngineComesBackAsAMessage(t *testing.T) {
	reviewer := &stubPullReviewer{failure: errors.Join(domain.ErrConflict, errors.New("the owner has not let personas post"))}
	run := openedAsHost(t, reviewer)

	text, isError := run("pull_request_read", `{"address":"`+pullAddress+`"}`)
	require.True(t, isError)
	require.Contains(t, text, "the owner has not let personas post")

	text, isError = run("pull_request_review", `{"address":"`+pullAddress+`","verdict":"comment","body":"x"}`)
	require.True(t, isError)
	require.Contains(t, text, "the owner has not let personas post")
}

func TestPullRequestTools_BadInputIsRejectedBeforeTheEngineIsAsked(t *testing.T) {
	reviewer := &stubPullReviewer{}
	run := openedAsHost(t, reviewer)

	for _, bad := range []string{
		`{"address":"` + pullAddress + `","verdict":"merge","body":"x"}`,
		`{"address":"` + pullAddress + `","verdict":"--approve","body":"x"}`,
		`{"address":"` + pullAddress + `","body":"x"}`,
		`{"address":"` + pullAddress + `","verdict":"comment","body":"x","force":true}`,
	} {
		_, isError := run("pull_request_review", bad)
		require.True(t, isError, bad)
	}
	_, isError := run("pull_request_read", `{"address":"`+pullAddress+`","extra":1}`)
	require.True(t, isError)
	require.Empty(t, reviewer.posted)
	require.Empty(t, reviewer.read)
}
