package run_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type offeredCall struct {
	persona domain.PersonaID
	role    domain.Role
	run     domain.RunID
	dir     string
}

type restoredCall struct {
	refs []domain.OfferedSkill
	dir  string
}

type fakeSkills struct {
	gate      chan struct{}
	entered   chan struct{}
	mu        sync.Mutex
	restores  []restoredCall
	offers    []offeredCall
	discarded []string
	failure   error
	refs      []domain.OfferedSkill
	hidden    []string
}

func (f *fakeSkills) HiddenSkills(context.Context, domain.PersonaID, domain.Role) ([]string, error) {
	return f.hidden, nil
}

func (f *fakeSkills) OfferSkills(_ context.Context, persona domain.PersonaID, role domain.Role, id domain.RunID, dir string, _ ...domain.SkillOfferMode) (domain.SkillOffer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offers = append(f.offers, offeredCall{persona, role, id, dir})
	if f.failure != nil {
		return domain.SkillOffer{}, f.failure
	}
	offer := domain.SkillOffer{Refs: f.refs, Hidden: f.hidden}
	if len(f.refs) > 0 {
		offer.Section = "SKILLS-SECTION " + id.String()
	}
	return offer, nil
}

func (f *fakeSkills) RestoreSkills(_ context.Context, refs []domain.OfferedSkill, dir string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restores = append(f.restores, restoredCall{refs, dir})
	return nil
}

func (f *fakeSkills) restored() []restoredCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]restoredCall(nil), f.restores...)
}

func (f *fakeSkills) DiscardSkills(_ context.Context, dir string) error {
	f.mu.Lock()
	gate, entered := f.gate, f.entered
	f.gate = nil
	f.mu.Unlock()
	if gate != nil {
		close(entered)
		<-gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discarded = append(f.discarded, dir)
	return nil
}

func (f *fakeSkills) offered() []offeredCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]offeredCall(nil), f.offers...)
}

func (f *fakeSkills) discards() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.discarded...)
}

const skillsRoot = "/data/skills/runs"

func skillsDirOf(runID string) string { return skillsRoot + "/" + runID }

func skillFileOf(runID string) string {
	return skillsDirOf(runID) + "/" + domain.RunSkillsFolderName + "/small-changes/SKILL.md"
}

func skilledRequest() run.StartInRequest {
	req := startRequest()
	req.Task.Regular = true
	req.Task.AddDirs = []string{"/data/ws/shared"}
	return req
}

func (r *rig) goLiveRegular(t *testing.T) (run.RunView, *fakeSession) {
	t.Helper()
	view, err := r.svc.StartIn(t.Context(), skilledRequest())
	require.NoError(t, err)
	session := r.rt.last()
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Bash", "Read", "Skill"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	return view, session
}

func skilledRig(t *testing.T) (*rig, *fakeSkills) {
	t.Helper()
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, SkillsRoot: skillsRoot})
	skills := &fakeSkills{refs: []domain.OfferedSkill{{ID: "small-changes", Hash: "abc123"}}}
	r.svc.WithSkills(skills)
	return r, skills
}

func startedEvent(t *testing.T, r *rig, id string) domain.RunStarted {
	t.Helper()
	for _, e := range r.history(t, id) {
		if started, ok := e.(domain.RunStarted); ok {
			return started
		}
	}
	t.Fatalf("run %s has no run.started event", id)
	return domain.RunStarted{}
}

func readInput(path string) []byte {
	raw, _ := json.Marshal(map[string]string{"file_path": path})
	return raw
}

func TestStartIn_ATaskInAFolderWithAnAddedRootIsStillOfferedItsSkillsBesideTheRoot(t *testing.T) {
	r, skills := skilledRig(t)
	req := skilledRequest()
	req.Workspace = "/home/me/notes"
	req.Task.AddDirs = nil
	req.Task.ForTask = true
	req.Task = req.Task.InRoots([]domain.RootPlace{
		{Root: "notes", Folder: "/home/me/notes", InPlace: true},
		{Root: "config", Folder: "/home/me/.config/app", InPlace: true},
	})

	view, err := r.svc.StartIn(t.Context(), req)

	require.NoError(t, err)
	session := r.rt.last()
	require.True(t, session.spec.InPlace)
	require.Equal(t, []string{"/home/me/.config/app", skillsDirOf(view.ID)}, session.spec.AddDirs)
	require.Equal(t, []offeredCall{{persona: "erlich", role: domain.RoleHost, run: domain.RunID(view.ID), dir: skillsDirOf(view.ID)}}, skills.offered())
	require.Equal(t, []domain.OfferedSkill{{ID: "small-changes", Hash: "abc123"}}, startedEvent(t, r, view.ID).Skills)
}

func TestStartIn_ARegularRunIsOfferedTheSkillsOfItsPersonaInItsOwnFolderAndTheStartEventSaysWhich(t *testing.T) {
	r, skills := skilledRig(t)

	view, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	session := r.rt.last()
	require.Equal(t, []string{"do the task\n\nSKILLS-SECTION " + view.ID}, session.sentTexts())
	require.Equal(t, []offeredCall{{persona: "erlich", role: domain.RoleHost, run: domain.RunID(view.ID), dir: skillsDirOf(view.ID)}}, skills.offered())
	require.Equal(t, []string{"/data/ws/shared", skillsDirOf(view.ID)}, session.spec.AddDirs)
	require.Equal(t, []domain.OfferedSkill{{ID: "small-changes", Hash: "abc123"}}, startedEvent(t, r, view.ID).Skills)
}

func TestStart_AConfinedRunIsOfferedNoSkill(t *testing.T) {
	r, skills := skilledRig(t)

	_, session := r.confined(t, "erlich", "do it")

	require.Empty(t, skills.offered())
	require.Equal(t, []string{"do it"}, session.sentTexts())
}

func TestStartIn_TheOwnersConversationIsOfferedThePersonasSkillsAndTheThreadKeepsTheOwnersWords(t *testing.T) {
	r, skills := skilledRig(t)
	r.addPersona(t, "celeste", domain.RolePM)

	view, err := r.svc.StartIn(t.Context(), r.regularRequest("celeste"))

	require.NoError(t, err)
	require.Equal(t, []offeredCall{{persona: "celeste", role: domain.RolePM, run: domain.RunID(view.ID), dir: skillsDirOf(view.ID)}}, skills.offered())
	require.Equal(t, []string{"hello\n\nSKILLS-SECTION " + view.ID}, r.rt.last().sentTexts())
	require.Equal(t, "hello", ownerSaidOf(t, r, view.ID))
}

func ownerSaidOf(t *testing.T, r *rig, id string) string {
	t.Helper()
	for _, e := range r.history(t, id) {
		if said, ok := e.(domain.RunMessage); ok && said.Role == domain.RoleOwner {
			return said.Text
		}
	}
	t.Fatalf("run %s has no owner message", id)
	return ""
}

func TestStartIn_WithNoSkillsFolderConfiguredARunIsOfferedNoSkill(t *testing.T) {
	r := newRig(t)
	skills := &fakeSkills{refs: []domain.OfferedSkill{{ID: "small-changes", Hash: "abc"}}}
	r.svc.WithSkills(skills)

	_, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	require.Empty(t, skills.offered())
	require.Equal(t, []string{"do the task"}, r.rt.last().sentTexts())
}

func TestStartIn_SkillsThatCannotBePreparedNeverStopARun(t *testing.T) {
	r, skills := skilledRig(t)
	skills.failure = errors.New("disk full")

	view, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	require.Equal(t, []string{"do the task"}, r.rt.last().sentTexts())
	require.Empty(t, startedEvent(t, r, view.ID).Skills)
	require.Empty(t, skills.discards(), "nothing was made, so nothing is removed")
	require.Equal(t, []string{"/data/ws/shared"}, r.rt.last().spec.AddDirs)
}

func TestStartIn_ARunStartedWithNoSkillsOnForItsPersonaSaysNothingAboutThem(t *testing.T) {
	r, skills := skilledRig(t)
	skills.refs = nil

	view, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.NoError(t, err)
	require.Len(t, r.rt.last().sentTexts(), 1)
	require.Empty(t, startedEvent(t, r, view.ID).Skills)
	require.Equal(t, []string{"/data/ws/shared"}, r.rt.last().spec.AddDirs)
}

func TestStartIn_ARunThatFailsToStartRemovesTheCopiesItMade(t *testing.T) {
	r, skills := skilledRig(t)
	r.rt.startErr = errors.New("claude is gone")

	_, err := r.svc.StartIn(t.Context(), skilledRequest())

	require.Error(t, err)
	require.Len(t, skills.discards(), 1)
}

func TestStop_TheCopiesAreRemovedWhenTheRunEndsForGood(t *testing.T) {
	r, skills := skilledRig(t)
	view, _ := r.goLiveRegular(t)
	require.Empty(t, skills.discards())

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))

	eventually.Until(t, func() bool { return len(skills.discards()) == 1 }, 5*time.Second, 10*time.Millisecond, "the copies were removed")
	require.Equal(t, []string{skillsDirOf(view.ID)}, skills.discards())
}

func TestSkillsFolder_ARegularRunReadsItsCopiesAndTheRestOfTheEnginesFolderButWritesNoneOfIt(t *testing.T) {
	r, _ := skilledRig(t)
	view, session := r.goLiveRegular(t)

	for name, path := range map[string]string{
		"its own copy":              skillFileOf(view.ID),
		"the library":               "/data/skills/shipped/small-changes/SKILL.md",
		"the choices":               "/data/skills/choices.json",
		"the launch token":          "/data/run/ui-token",
		"another run's copy":        skillFileOf("other-run"),
		"out of the folder by dots": skillsDirOf(view.ID) + "/.claude/skills/../../../../../run/ui-token",
	} {
		require.Equal(t, run.VerdictLeftToRuntime, decideRead(t, session, "r-"+name, path).Verdict, name)
		write, err := session.spec.Controller.Decide(t.Context(), run.ToolRequest{SessionID: session.id, ToolUseID: "w-" + name, Tool: "Write", Input: []byte(`{"file_path":"` + path + `","content":"x"}`)})
		require.NoError(t, err)
		require.Equal(t, run.VerdictDeny, write.Verdict, name)
	}
}

func TestResume_ACrashedRegularRunGetsBackTheSkillsItWasOfferedAndStillReadsThemWithoutADenial(t *testing.T) {
	r, skills := skilledRig(t)
	view, session := r.goLiveRegular(t)
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): skilledRequest().Task}})
	session.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	require.Equal(t, []string{skillsDirOf(view.ID)}, skills.discards(), "the copies go when the process does")

	_, err := r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	require.Len(t, skills.offered(), 1, "the run is not offered again")
	require.Equal(t, []restoredCall{{refs: []domain.OfferedSkill{{ID: "small-changes", Hash: "abc123"}}, dir: skillsDirOf(view.ID)}}, skills.restored())
	require.Contains(t, r.rt.last().spec.AddDirs, skillsDirOf(view.ID))
	require.Equal(t, run.VerdictLeftToRuntime, decideRead(t, r.rt.last(), "u1", skillFileOf(view.ID)).Verdict)
}

func TestResume_ARunThatWasOfferedNoSkillRestoresNone(t *testing.T) {
	r, skills := skilledRig(t)
	interrupted := confinedRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.NoError(t, err)
	require.Empty(t, skills.restored())
}

func TestStartIn_TheNamesTheOwnerHasThatAreNotOnThePersonasListReachTheLaunchAndTheResume(t *testing.T) {
	r, skills := skilledRig(t)
	skills.hidden = []string{"grilling", "tdd"}
	view, session := r.goLiveRegular(t)
	require.Equal(t, []string{"grilling", "tdd"}, r.rt.last().spec.HiddenSkills)
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): skilledRequest().Task}})
	session.crash(137)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	_, err := r.svc.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, []string{"grilling", "tdd"}, r.rt.last().spec.HiddenSkills)
}
