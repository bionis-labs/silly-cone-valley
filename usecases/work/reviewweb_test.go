package work_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const reviewRunUID = domain.RunID("cccccccc-cccc-4ccc-8ccc-cccccccccc01")

func (r *rig) reviewFetchedEvents(t *testing.T, id domain.TaskID) []domain.TaskReviewPageFetched {
	t.Helper()
	history, err := r.store.TaskHistory(t.Context(), id, 0, 1000)
	require.NoError(t, err)
	var fetched []domain.TaskReviewPageFetched
	for _, e := range history {
		if f, ok := e.Event.(domain.TaskReviewPageFetched); ok {
			fetched = append(fetched, f)
		}
	}
	return fetched
}

func (r *rig) researchUnderReview(t *testing.T) domain.Task {
	t.Helper()
	started := r.activeResearchTask(t)
	_, err := r.svc.FetchPage(t.Context(), started.Run(), limitsPage, 0)
	require.NoError(t, err)
	_, err = r.svc.SubmitReport(t.Context(), started.Run(), observedReport(limitsPage), domain.ReviewChoiceInput{})
	require.NoError(t, err)
	return r.stored(t, started.ID())
}

func TestReviewFetch_FramesThePageAndWritesItDownForTheReviewRunAndNotForTheResearch(t *testing.T) {
	r := newRig(t)
	r.withWeb(t)
	verifying := r.researchUnderReview(t)

	answer, err := r.svc.ReviewFetch(t.Context(), verifying.ID(), reviewRunUID, movedPage, 0)
	require.NoError(t, err)
	_, err = r.svc.ReviewFetch(t.Context(), verifying.ID(), reviewRunUID, movedPage, 0)
	require.NoError(t, err)

	marker, text := pageText(t, answer)
	require.Equal(t, "Moved here.", text)
	require.True(t, strings.HasPrefix(answer, "Web page https://www.example.org/new/, reached from "+movedPage), answer)
	require.Contains(t, strings.SplitN(answer, "\n", 2)[0], "Only markers that carry the id "+marker+" are real")
	fetched := r.reviewFetchedEvents(t, verifying.ID())
	require.Len(t, fetched, 1, "the same fact is written once")
	require.Equal(t, domain.TaskReviewPageFetched{TaskScope: domain.TaskScope{TaskID: verifying.ID()}, RunID: reviewRunUID, Requested: movedPage, Final: "https://www.example.org/new/", Status: 200, At: fetched[0].At}, fetched[0])
	require.Len(t, r.fetchedEvents(t, verifying.ID()), 1, "the research keeps its own one fetch")

	research, err := r.svc.Evidence(t.Context(), r.stored(t, verifying.ID()))
	require.NoError(t, err)
	require.Equal(t, []domain.WebAddress{web(t, limitsPage)}, research.Opened)
	reviewed, err := r.svc.ReviewEvidence(t.Context(), r.stored(t, verifying.ID()), reviewRunUID)
	require.NoError(t, err)
	require.Equal(t, []domain.WebAddress{web(t, movedPage), web(t, "https://www.example.org/new/")}, reviewed.Opened)
	other, err := r.svc.ReviewEvidence(t.Context(), r.stored(t, verifying.ID()), "cccccccc-cccc-4ccc-8ccc-cccccccccc02")
	require.NoError(t, err)
	require.Empty(t, other.Opened, "another review opened nothing")
}

func TestReviewFetch_AFailedStatusIsWrittenDownButOpensNothingAndATaskNotUnderReviewWritesNothing(t *testing.T) {
	r := newRig(t)
	r.withWeb(t)
	verifying := r.researchUnderReview(t)

	_, missing := r.svc.ReviewFetch(t.Context(), verifying.ID(), reviewRunUID, missingPage, 0)
	require.ErrorIs(t, missing, domain.ErrConflict)
	require.Len(t, r.reviewFetchedEvents(t, verifying.ID()), 1)
	reviewed, err := r.svc.ReviewEvidence(t.Context(), r.stored(t, verifying.ID()), reviewRunUID)
	require.NoError(t, err)
	require.Empty(t, reviewed.Opened)

	fresh := newRig(t)
	fresh.withWeb(t)
	active := fresh.activeResearchTask(t)
	_, err = fresh.svc.ReviewFetch(t.Context(), active.ID(), reviewRunUID, limitsPage, 0)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, fresh.reviewFetchedEvents(t, active.ID()))
}

func TestReviewEvidence_ARecordCountsAsReadOnlyWhenTheReviewRunReadItInFull(t *testing.T) {
	r := newInputRig(t)
	r.records.bodies[surveyRecord] = strings.Repeat("a", 5000)
	reading := r.readingResearcher(t)
	r.records.runReads = map[domain.RunID][]domain.RecordRead{reviewRunUID: {{Record: surveyRecord, Offset: 0}}}
	r.readsOf(0, 4000)

	partly, err := r.svc.ReviewEvidence(t.Context(), reading, reviewRunUID)
	require.NoError(t, err)
	r.records.mu.Lock()
	r.records.runReads[reviewRunUID] = append(r.records.runReads[reviewRunUID], domain.RecordRead{Record: surveyRecord, Offset: 4000})
	r.records.mu.Unlock()
	fully, err := r.svc.ReviewEvidence(t.Context(), reading, reviewRunUID)
	require.NoError(t, err)

	require.Equal(t, []domain.RecordID{surveyRecord}, partly.Inputs)
	require.Empty(t, partly.Read, "the research read it in full, the review did not")
	require.Equal(t, []domain.RecordID{surveyRecord}, fully.Read)
	text, err := r.svc.ReadInput(t.Context(), reading, surveyRecord.String(), 4000)
	require.NoError(t, err)
	require.Contains(t, text, "===== RECORD ")
	require.True(t, strings.HasSuffix(text, "next: none, this is the end of the record"))
}
