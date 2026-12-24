package ghwatch_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/ghwatch"
)

const answer = `{"data":{
"authored":{"nodes":[
 {"number":7,"title":"Add the thing","url":"https://github.com/bionis-labs/scv/pull/7","state":"OPEN","isDraft":false,"mergeable":"CONFLICTING","reviewDecision":"CHANGES_REQUESTED","headRefOid":"abc123","isCrossRepository":true,
  "repository":{"nameWithOwner":"bionis-labs/scv"},"author":{"login":"zhad"},
  "comments":{"totalCount":2,"nodes":[{"createdAt":"2026-12-17T10:00:00Z","author":{"login":"zhad"}}]},
  "reviewThreads":{"totalCount":1,"nodes":[{"comments":{"nodes":[{"createdAt":"2026-12-17T11:00:00Z","author":{"login":"dani"}}]}}]},
  "latestReviews":{"nodes":[{"submittedAt":"2026-12-17T09:00:00Z","author":{"login":"erlich"}}]},
  "commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE"}}}]}}]},
"closed":{"nodes":[
 {"number":5,"title":"Old","url":"https://github.com/bionis-labs/scv/pull/5","state":"MERGED","isDraft":false,"mergeable":"UNKNOWN","reviewDecision":null,
  "repository":{"nameWithOwner":"bionis-labs/scv"},"author":{"login":"zhad"},
  "comments":{"totalCount":0,"nodes":[]},"reviewThreads":{"totalCount":0,"nodes":[]},"latestReviews":{"nodes":[]},"commits":{"nodes":[]}}]},
"asked":{"nodes":[
 {"number":9,"title":"Theirs","url":"https://github.com/other/repo/pull/9","state":"OPEN","isDraft":true,"mergeable":"MERGEABLE","reviewDecision":"REVIEW_REQUIRED",
  "repository":{"nameWithOwner":"other/repo"},"author":{"login":"dani"},
  "comments":{"totalCount":0,"nodes":[]},"reviewThreads":{"totalCount":0,"nodes":[]},"latestReviews":{"nodes":[]},
  "commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"PENDING"}}}]}}]},
"tagged":{"nodes":[
 {"number":9,"title":"Theirs","url":"https://github.com/other/repo/pull/9","state":"OPEN","isDraft":true,"mergeable":"MERGEABLE","reviewDecision":null,
  "repository":{"nameWithOwner":"other/repo"},"author":{"login":"dani"},
  "comments":{"totalCount":0,"nodes":[]},"reviewThreads":{"totalCount":0,"nodes":[]},"latestReviews":{"nodes":[]},"commits":{"nodes":[]}},
 {"number":11,"title":"Ghost","url":"https://github.com/other/repo/pull/11","state":"OPEN","isDraft":false,"mergeable":"MERGEABLE","reviewDecision":null,
  "repository":{"nameWithOwner":"other/repo"},"author":null,
  "comments":{"totalCount":0,"nodes":[]},"reviewThreads":{"totalCount":0,"nodes":[]},"latestReviews":{"nodes":[]},"commits":{"nodes":[]}}]}}}`

func TestParse_AnAnswerBecomesOneSightPerPullWithEveryReasonItWasFound(t *testing.T) {
	t.Parallel()
	sights, err := ghwatch.Parse([]byte(answer))
	require.NoError(t, err)
	require.Len(t, sights, 4)

	mine := sights[0]
	require.Equal(t, domain.PullRef{Repo: "bionis-labs/scv", Number: 7}, mine.Ref)
	require.Equal(t, "zhad", mine.Author)
	require.Equal(t, domain.ChecksFailing, mine.Checks)
	require.Equal(t, domain.DecisionChangesRequested, mine.Decision)
	require.True(t, mine.Conflicts)
	require.Equal(t, 3, mine.Talk)
	require.Equal(t, "dani", mine.LastVoice)
	require.Equal(t, "abc123", mine.Head)
	require.True(t, mine.Fork)

	require.Equal(t, domain.PullMerged, sights[1].State)
	require.Equal(t, domain.ChecksNone, sights[1].Checks)

	theirs := sights[2]
	require.True(t, theirs.ReviewRequested)
	require.True(t, theirs.Mentioned)
	require.True(t, theirs.Draft)
	require.Equal(t, domain.ChecksPending, theirs.Checks)

	require.Empty(t, sights[3].Author)
}

func TestParse_ARefusedSearchIsAnErrorNotAnEmptyWatch(t *testing.T) {
	t.Parallel()
	_, err := ghwatch.Parse([]byte(`{"errors":[{"message":"Bad credentials"}]}`))
	require.ErrorContains(t, err, "Bad credentials")
	_, err = ghwatch.Parse([]byte(`not json`))
	require.Error(t, err)
}

func TestParse_ARedRollupIsFailedOnlyWhenSomeCheckReallyFailed(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		contexts string
		more     bool
		want     domain.PullChecks
	}{
		"only cancelled":         {`{"conclusion":"CANCELLED"},{"conclusion":"SUCCESS"}`, false, domain.ChecksUnfinished},
		"waiting for a person":   {`{"conclusion":"ACTION_REQUIRED"}`, false, domain.ChecksUnfinished},
		"timed out":              {`{"conclusion":"TIMED_OUT"}`, false, domain.ChecksFailing},
		"one failed":             {`{"conclusion":"CANCELLED"},{"conclusion":"FAILURE"}`, false, domain.ChecksFailing},
		"a failed commit status": {`{"conclusion":"CANCELLED"},{"state":"ERROR"}`, false, domain.ChecksFailing},
		"more than were read":    {`{"conclusion":"CANCELLED"}`, true, domain.ChecksFailing},
		"nothing that is red":    {``, false, domain.ChecksFailing},
	}
	for name, c := range cases {
		raw := fmt.Sprintf(`{"data":{"authored":{"nodes":[{"number":1,"repository":{"nameWithOwner":"o/r"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE","contexts":{"pageInfo":{"hasNextPage":%t},"nodes":[%s]}}}}]}}]}}}`, c.more, c.contexts)
		sights, err := ghwatch.Parse([]byte(raw))
		require.NoError(t, err, name)
		require.Equal(t, c.want, sights[0].Checks, name)
	}
}
