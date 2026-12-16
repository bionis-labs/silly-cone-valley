package mcpgateway_test

import (
	"context"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

type stubResearchReviewer struct {
	stubReviewer
	inputs  bool
	fetched []string
	read    []string
}

func (a *stubResearchReviewer) Brief(ctx context.Context, run domain.RunID) (review.Brief, error) {
	brief, err := a.stubReviewer.Brief(ctx, run)
	brief.SpotCheck = []review.SpotClaim{{Claim: "c2", Line: 14, Sources: []review.SpotSource{{Source: "s1", Ref: "https://example.org/a", Tool: domain.WebFetchTool}, {Source: "s3", Ref: "record:research/x", Tool: domain.RecordsReadTool}}}}
	return brief, err
}

func (a *stubResearchReviewer) HasInputs(context.Context, domain.RunID) (bool, error) {
	return a.inputs, nil
}

func (a *stubResearchReviewer) ReadRecord(_ context.Context, _ domain.RunID, id string, _ int) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.read = append(a.read, id)
	return "record " + id, nil
}

func (a *stubResearchReviewer) FetchPage(_ context.Context, run domain.RunID, url string, _ int) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fetched = append(a.fetched, run.String()+" "+url)
	return "page " + url, nil
}

func TestResearchReviewTools_AResearchReviewAlsoGetsWebFetchAndRecordsReadOnlyWhenTheTaskHasInputs(t *testing.T) {
	box, client, _ := reviewRig(t)
	plain := &stubResearchReviewer{}
	withInputs := &stubResearchReviewer{inputs: true}

	plainAccess, err := box.OpenResearchReview(t.Context(), "run-1", plain)
	require.NoError(t, err)
	inputsAccess, err := box.OpenResearchReview(t.Context(), "run-2", withInputs)
	require.NoError(t, err)
	codeAccess, err := box.OpenReview(t.Context(), "run-3", withInputs)
	require.NoError(t, err)

	require.Equal(t, []string{"review_context", "review_diff", "review_verdict", "web_fetch"}, toolNames(t, client, tokenOf(t, plainAccess)))
	require.Equal(t, []string{"records_read", "review_context", "review_diff", "review_verdict", "web_fetch"}, toolNames(t, client, tokenOf(t, inputsAccess)))
	require.Equal(t, []string{"review_context", "review_diff", "review_verdict"}, toolNames(t, client, tokenOf(t, codeAccess)), "a code review has no web")

	_, body := call(client, tokenOf(t, inputsAccess), "web_fetch", `{"url":"https://example.org/a"}`)
	text, isError := resultText(t, body)
	require.False(t, isError)
	require.Equal(t, "page https://example.org/a", text)
	_, body = call(client, tokenOf(t, inputsAccess), "records_read", `{"id":"research/x"}`)
	text, _ = resultText(t, body)
	require.Equal(t, "record research/x", text)
	require.Equal(t, []string{"run-2 https://example.org/a"}, withInputs.fetched)
	require.Equal(t, []string{"research/x"}, withInputs.read)
}

func TestResearchReviewTools_ContextListsTheSpotCheckWithTheToolThatOpensEachSource(t *testing.T) {
	box, client, _ := reviewRig(t)
	access, err := box.OpenResearchReview(t.Context(), "run-1", &stubResearchReviewer{})
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "review_context", `{}`)

	text, _ := resultText(t, body)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(text), &got))
	require.Equal(t, []any{map[string]any{"claim": "c2", "line": 14.0, "sources": []any{
		map[string]any{"source": "s1", "ref": "https://example.org/a", "open_with": domain.WebFetchTool},
		map[string]any{"source": "s3", "ref": "record:research/x", "open_with": domain.RecordsReadTool},
	}}}, got["spot_check"])
}

func TestReviewTools_ACodeReviewsContextHasNoSpotCheck(t *testing.T) {
	box, client, reviewer := reviewRig(t)
	access, err := box.OpenReview(t.Context(), "run-1", reviewer)
	require.NoError(t, err)

	_, body := call(client, tokenOf(t, access), "review_context", `{}`)

	text, _ := resultText(t, body)
	require.NotContains(t, text, "spot_check")
}
