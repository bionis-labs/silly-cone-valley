package run_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type knowledgeOffered struct {
	run     domain.RunID
	dir     string
	section bool
}

type fakeKnowledge struct {
	mu       sync.Mutex
	offers   []knowledgeOffered
	released []domain.RunID
	failure  error
}

func (f *fakeKnowledge) OfferKnowledge(_ context.Context, id domain.RunID, dir string, section bool) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offers = append(f.offers, knowledgeOffered{id, dir, section})
	if f.failure != nil {
		return "", f.failure
	}
	if !section {
		return "", nil
	}
	return "KNOWLEDGE-SECTION " + id.String(), nil
}

func (f *fakeKnowledge) ReleaseKnowledge(_ context.Context, id domain.RunID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.released = append(f.released, id)
	return nil
}

func (f *fakeKnowledge) offered() []knowledgeOffered {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]knowledgeOffered(nil), f.offers...)
}

func (f *fakeKnowledge) releases() []domain.RunID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]domain.RunID(nil), f.released...)
}

func knowingRig(t *testing.T) (*rig, *fakeSkills, *fakeKnowledge) {
	t.Helper()
	r, skills := skilledRig(t)
	known := &fakeKnowledge{}
	r.svc.WithKnowledge(known)
	return r, skills, known
}

func TestStartIn_ARegularRunReadsTheKnowledgeAfterItsSkillsAndBeforeItsChecklistAndTheThreadKeepsOnlyThePrompt(t *testing.T) {
	r, _, known := knowingRig(t)
	r.svc.WithChecklists(&fakeChecklists{list: keptList})

	view, err := r.svc.StartIn(t.Context(), checklistRequest())

	require.NoError(t, err)
	checklist := domain.ProgressSection(domain.RunID(view.ID), keptList)
	require.Equal(t, []string{"do the task\n\nSKILLS-SECTION " + view.ID + "\n\nKNOWLEDGE-SECTION " + view.ID + "\n\n" + checklist}, r.rt.last().sentTexts())
	require.Equal(t, "do the task", ownerSaidOf(t, r, view.ID), "the section is never recorded as the owner's words")
	require.Equal(t, []knowledgeOffered{{run: domain.RunID(view.ID), dir: skillsDirOf(view.ID), section: true}}, known.offered())
	require.Equal(t, []string{"/data/ws/shared", skillsDirOf(view.ID)}, r.rt.last().spec.AddDirs, "the copies share the run's folder with the skills")
}

func TestStartIn_ARunWithNoSkillStillGetsTheFolderOfItsKnowledgeCopies(t *testing.T) {
	r, skills, _ := knowingRig(t)
	skills.refs = nil

	view, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	require.Equal(t, []string{"do the task\n\nKNOWLEDGE-SECTION " + view.ID}, r.rt.last().sentTexts())
	require.Equal(t, []string{"/data/ws/shared", skillsDirOf(view.ID)}, r.rt.last().spec.AddDirs)
}

func TestStart_AConfinedRunIsOfferedNoKnowledge(t *testing.T) {
	r, _, known := knowingRig(t)

	_, session := r.confined(t, "erlich", "do it")

	require.Empty(t, known.offered())
	require.Equal(t, []string{"do it"}, session.sentTexts())
}

func TestStartIn_KnowledgeThatCannotBeCopiedNeverStopsARun(t *testing.T) {
	r, skills, known := knowingRig(t)
	skills.refs = nil
	known.failure = errors.New("disk full")

	_, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	require.Equal(t, []string{"do the task"}, r.rt.last().sentTexts())
	require.Equal(t, []string{"/data/ws/shared"}, r.rt.last().spec.AddDirs)
}

func TestStartIn_ARunThatFailsToStartReleasesItsKnowledgeCopies(t *testing.T) {
	r, _, known := knowingRig(t)
	r.rt.startErr = errors.New("claude is gone")

	_, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.Error(t, err)
	require.Len(t, known.releases(), 1)
}

func TestResume_ACrashedRunGetsItsKnowledgeCopiedAgainWithoutASecondSectionAndReleasesItWhenItEnds(t *testing.T) {
	r, _, known := knowingRig(t)
	view, session := r.goLiveRegular(t)
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): skilledRequest().Task}})
	session.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	require.Equal(t, []domain.RunID{domain.RunID(view.ID)}, known.releases(), "the copies go when the process does")

	_, err := r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	id := domain.RunID(view.ID)
	require.Equal(t, []knowledgeOffered{{run: id, dir: skillsDirOf(view.ID), section: true}, {run: id, dir: skillsDirOf(view.ID), section: false}}, known.offered())
	require.Contains(t, r.rt.last().spec.AddDirs, skillsDirOf(view.ID))
	for _, sent := range r.rt.last().sentTexts() {
		require.NotContains(t, sent, "KNOWLEDGE-SECTION")
	}

	resumed := r.rt.last()
	resumed.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Bash", "Read"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	require.NoError(t, r.svc.Stop(t.Context(), view.ID))
	eventually.Until(t, func() bool { return len(known.releases()) == 2 }, 5*time.Second, 10*time.Millisecond, "the copies were released at the end")
}
