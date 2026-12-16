package bridges

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	researchTaskUUID    = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77"
	researchGoalUUID    = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	researchProjectUUID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	firstRunUUID        = "11111111-1111-4111-8111-111111111111"
	secondRunUUID       = "22222222-2222-4222-8222-222222222222"
	researchCommit      = "b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2"
	researchTree        = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	otherCommit         = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
)

type fakeReports struct {
	text      string
	truncated bool
	err       error
	asked     []string
}

type oneRepository struct{}

func (oneRepository) GetProject(_ context.Context, id domain.ProjectID) (domain.Project, error) {
	repository, _ := domain.ParseRepository("/data/repo")
	branch, _ := domain.ParseBranch("main")
	name, _ := domain.ParseName("Demo")
	project, _ := domain.AddProject(id, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), time.Time{})
	return project, nil
}

func (f *fakeReports) Show(_ context.Context, root string, commit domain.GitHash, path string) (string, bool, error) {
	f.asked = append(f.asked, root+" "+commit.String()+" "+path)
	return f.text, f.truncated, f.err
}

type fakeResearchWriter struct {
	got  []records.ResearchDraft
	view records.View
	err  error
}

func (f *fakeResearchWriter) WriteResearch(_ context.Context, in records.ResearchDraft) (records.View, bool, error) {
	f.got = append(f.got, in)
	return f.view, f.err == nil, f.err
}

type pagedHistory struct{ entries []feed.Entry }

func (h pagedHistory) TaskHistory(_ context.Context, _ domain.TaskID, after uint64, limit int) ([]feed.Entry, error) {
	var out []feed.Entry
	for _, e := range h.entries {
		if e.Seq > after && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}

func verifiedResearchTask(t *testing.T) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(researchTaskUUID)
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID(researchGoalUUID)
	require.NoError(t, err)
	project, err := domain.ParseProjectID(researchProjectUUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Compare libraries", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	created, _, err := domain.CreateGoalTask(id, project, goalID, nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindResearch, nil, domain.ReviewChoice{})
	base, _ := domain.ParseGitHash(otherCommit)
	started, _, err := created.Start("laurie", domain.RunID(secondRunUUID), domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(researchCommit, researchTree)
	submitted, _, err := started.Submit(domain.RunID(secondRunUUID), subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}}, at)
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(id, g.ID(), subject, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	return verified
}

func submittedEntry(seq uint64, run, commit string) feed.Entry {
	return feed.Entry{Seq: seq, Event: domain.TaskSubmitted{TaskScope: domain.TaskScope{TaskID: researchTaskUUID}, RunID: domain.RunID(run), Commit: commit}}
}

func TestResearchPublisher_ReadsReportMdAtTheVerifiedCommitAndWritesItWithTheTaskItsPersonaAndTheRunThatSubmittedThatCommit(t *testing.T) {
	reports := &fakeReports{text: "the report"}
	writer := &fakeResearchWriter{view: records.View{ID: "research/2026-11-27-compare-libraries"}}
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	history := pagedHistory{entries: []feed.Entry{submittedEntry(1, firstRunUUID, researchCommit), submittedEntry(2, secondRunUUID, otherCommit)}}
	publisher := researchPublisher{projects: oneRepository{}, git: reports, records: writer, histories: history, now: func() time.Time { return now }}
	task := verifiedResearchTask(t)

	id, err := publisher.Publish(t.Context(), task)

	require.NoError(t, err)
	require.Equal(t, domain.RecordID("research/2026-11-27-compare-libraries"), id)
	require.Equal(t, []string{"/data/repo " + researchCommit + " report.md"}, reports.asked)
	require.Equal(t, []records.ResearchDraft{{
		Task: researchTaskUUID, Run: firstRunUUID, Project: researchProjectUUID, Title: "Compare libraries", Author: "laurie", Body: "the report", At: now,
	}}, writer.got)
}

func TestResearchPublisher_ARunThatCannotBeFoundInTheHistoryIsLeftOutAndTheReportIsStillPublished(t *testing.T) {
	writer := &fakeResearchWriter{view: records.View{ID: "research/2026-11-27-compare-libraries"}}
	publisher := researchPublisher{projects: oneRepository{}, git: &fakeReports{text: "x"}, records: writer, histories: pagedHistory{}, now: time.Now}

	_, err := publisher.Publish(t.Context(), verifiedResearchTask(t))

	require.NoError(t, err)
	require.Empty(t, writer.got[0].Run)
}

func TestResearchPublisher_ALongHistoryIsReadInPagesSoTheSubmitOfTheVerifiedCommitIsStillFound(t *testing.T) {
	var entries []feed.Entry
	for seq := uint64(1); seq <= historyPage; seq++ {
		entries = append(entries, feed.Entry{Seq: seq, Event: domain.TaskNoted{TaskScope: domain.TaskScope{TaskID: researchTaskUUID}}})
	}
	entries = append(entries, submittedEntry(historyPage+1, secondRunUUID, researchCommit))
	writer := &fakeResearchWriter{view: records.View{ID: "research/2026-11-27-compare-libraries"}}
	publisher := researchPublisher{projects: oneRepository{}, git: &fakeReports{text: "x"}, records: writer, histories: pagedHistory{entries: entries}, now: time.Now}

	_, err := publisher.Publish(t.Context(), verifiedResearchTask(t))

	require.NoError(t, err)
	require.Equal(t, secondRunUUID, writer.got[0].Run)
}

func TestResearchPublisher_AReportThatCannotBeReadOrWasCutOrIsRefusedByTheVaultIsNeverPublishedAndTheErrorComesBack(t *testing.T) {
	boom := errors.New("the vault is read-only")
	for name, c := range map[string]struct {
		reports *fakeReports
		writer  *fakeResearchWriter
		want    string
	}{
		"unreadable": {&fakeReports{err: errors.New("no such blob")}, &fakeResearchWriter{}, "no such blob"},
		"cut":        {&fakeReports{text: "half", truncated: true}, &fakeResearchWriter{}, "longer than the engine reads"},
		"refused":    {&fakeReports{text: "x"}, &fakeResearchWriter{err: boom}, "the vault is read-only"},
	} {
		t.Run(name, func(t *testing.T) {
			publisher := researchPublisher{projects: oneRepository{}, git: c.reports, records: c.writer, histories: pagedHistory{}, now: time.Now}

			id, err := publisher.Publish(t.Context(), verifiedResearchTask(t))

			require.ErrorContains(t, err, c.want)
			require.Empty(t, id)
			if name != "refused" {
				require.Empty(t, c.writer.got, "nothing reaches the vault")
			}
		})
	}
}
