package bridges

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (w *sourceWorld) researchTask(t *testing.T) domain.Task {
	t.Helper()
	goal := w.goal(t)
	id, err := domain.ParseTaskID(goalTaskUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Compare limiters", Objective: "Which limiter?", Criteria: []string{"names the trade-off"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, w.project.ID(), goal.ID(), nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, contract, domainTime())
	require.NoError(t, err)
	return created
}

func TestWorkSource_AResearchTaskWorksInADetachedWorktreeAndKeepsItsReportOnABranchOfTheOwnersRepository(t *testing.T) {
	w := newSourceWorld(t)
	task := w.researchTask(t)
	laurie := domain.Cast()[len(domain.Cast())-1]
	for _, p := range domain.Cast() {
		if p.Role() == domain.RoleResearcher {
			laurie = p
		}
	}
	tip := git(t, w.repo, "rev-parse", "main")

	prepared, err := w.source.Prepare(t.Context(), task, w.project, laurie, w.goal(t))

	require.NoError(t, err)
	require.Equal(t, w.project.Home().Repository().TaskWorktree(task.ID()), prepared.Root)
	require.Equal(t, tip, git(t, prepared.Root, "rev-parse", "HEAD"), "the run reads the project at the goal's tip")
	require.Equal(t, "HEAD", git(t, prepared.Root, "rev-parse", "--abbrev-ref", "HEAD"), "detached, on no branch")
	require.Equal(t, git(t, w.repo, "rev-parse", task.Branch().String()), prepared.Pin.Base("").String(), "the pin's base is the engine's first commit on the report branch")
	require.Equal(t, git(t, w.repo, "rev-parse", "4b825dc642cb6eb9a060e54bf8d69288fbee4904^{tree}"), git(t, w.repo, "rev-parse", prepared.Pin.Base("").String()+"^{tree}"), "and it is empty")
	require.Equal(t, "main", git(t, w.repo, "rev-parse", "--abbrev-ref", "HEAD"))
	require.Empty(t, git(t, w.repo, "status", "--porcelain"))
}

func TestWorkSource_ALaterAttemptAtAResearchTaskFindsTheSameScratchRepositoryAndPin(t *testing.T) {
	w := newSourceWorld(t)
	task := w.researchTask(t)
	goal := w.goal(t)
	first, err := w.source.Prepare(t.Context(), task, w.project, domain.Cast()[0], goal)
	require.NoError(t, err)
	started, _, err := task.Start("laurie", "11111111-1111-4111-8111-111111111111", first.Pin, domainTime())
	require.NoError(t, err)

	again, err := w.source.Prepare(t.Context(), started, w.project, domain.Cast()[0], goal)

	require.NoError(t, err)
	require.Equal(t, first, again)
}

func TestWorkSource_TheReportIsCommittedOnTheReportBranchAsThePersonaAndOnlyThatFileChanges(t *testing.T) {
	w := newSourceWorld(t)
	task := w.researchTask(t)
	var laurie domain.Persona
	for _, p := range domain.Cast() {
		if p.Role() == domain.RoleResearcher {
			laurie = p
		}
	}
	prepared, err := w.source.Prepare(t.Context(), task, w.project, laurie, w.goal(t))
	require.NoError(t, err)
	started, _, err := task.Start(laurie.ID(), "11111111-1111-4111-8111-111111111111", prepared.Pin, domainTime())
	require.NoError(t, err)

	subject, err := w.source.CommitReport(t.Context(), started, w.project, laurie, "the report")

	require.NoError(t, err)
	scratch := w.repo
	require.Equal(t, subject.Commit().String(), git(t, scratch, "rev-parse", task.Branch().String()))
	require.Equal(t, "research: Compare limiters", git(t, scratch, "log", "-1", "--format=%s", task.Branch().String()))
	require.Equal(t, laurie.ID().String()+"@scv.local", git(t, scratch, "log", "-1", "--format=%ae", task.Branch().String()))
	require.Equal(t, "report.md", git(t, scratch, "diff", "--name-only", prepared.Pin.Base("").String(), subject.Commit().String()))
	require.Equal(t, "the report", git(t, scratch, "show", subject.Commit().String()+":report.md"))

	second, err := w.source.CommitReport(t.Context(), started, w.project, laurie, "the second report")

	require.NoError(t, err)
	require.Equal(t, subject.Commit().String(), git(t, scratch, "rev-parse", second.Commit().String()+"^"), "a second report is committed on the first, not on the engine's base")
	require.Equal(t, second.Commit().String(), git(t, scratch, "rev-parse", task.Branch().String()))
	require.Equal(t, "the second report", git(t, scratch, "show", second.Commit().String()+":report.md"))
	require.Equal(t, "report.md", git(t, scratch, "diff", "--name-only", subject.Commit().String(), second.Commit().String()))
	require.Equal(t, "3", git(t, scratch, "rev-list", "--count", task.Branch().String()))
}
