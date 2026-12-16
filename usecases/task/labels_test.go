package task_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func (r *rig) withFloor(t *testing.T, people ...domain.Persona) *task.Service {
	t.Helper()
	var events []domain.Event
	for _, p := range people {
		events = append(events, p.Created(r.env.Now()))
	}
	require.NoError(t, r.store.Seed(t.Context(), people, events...))
	return r.svc.WithPersonas(r.store)
}

func floorPersona(t *testing.T, id string) domain.Persona {
	t.Helper()
	name, err := domain.ParseName(id)
	require.NoError(t, err)
	return domain.NewPersona(domain.PersonaID(id), name, domain.RoleBuilder)
}

func TestCreateTask_CarriesAWorkTypeAnOwnerAndASizeToTheViewAndTheEvent(t *testing.T) {
	r := newRig(t)
	svc := r.withFloor(t, floorPersona(t, "erlich"))

	view, err := svc.CreateTask(t.Context(), task.CreateTaskInput{
		ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{WorkType: "Fix", Owner: "erlich", Size: "xl"},
	})

	require.NoError(t, err)
	require.Equal(t, "fix", view.WorkType)
	require.Equal(t, "erlich", view.Owner)
	require.Equal(t, "XL", view.Size)
	require.Empty(t, view.Role)
	again, err := svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, view.WorkType, again.WorkType)
	require.Equal(t, view.Owner, again.Owner)
	require.Equal(t, view.Size, again.Size)
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	created, ok := entries[len(entries)-1].Event.(domain.TaskCreated)
	require.True(t, ok)
	require.Equal(t, domain.WorkFix, created.WorkType)
	require.Equal(t, domain.PersonaID("erlich"), created.Owner)
	require.Equal(t, domain.SizeXL, created.Size)
}

func TestCreateTask_WithoutLabelsStillWorks(t *testing.T) {
	r := newRig(t)

	view, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract()})

	require.NoError(t, err)
	require.Empty(t, view.WorkType)
	require.Empty(t, view.Owner)
	require.Empty(t, view.Size)
}

func TestCreateTask_RefusesBadLabelsAndSavesNothing(t *testing.T) {
	r := newRig(t)
	svc := r.withFloor(t, floorPersona(t, "erlich"))
	project := r.project(t).ID
	before := len(r.events(t))
	for name, labels := range map[string]domain.TaskLabelsInput{
		"work type":     {WorkType: "party"},
		"size":          {Size: "XXL"},
		"malformed id":  {Owner: "Big Head"},
		"unknown owner": {Owner: "nobody"},
	} {
		_, err := svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project, Contract: goodContract(), Labels: labels})

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
	require.Len(t, r.events(t), before)
}

func TestCreateTask_RefusesAnOwnerWhoWasSentHome(t *testing.T) {
	r := newRig(t)
	svc := r.withFloor(t, floorPersona(t, "erlich"))
	_, err := r.store.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		gone, events := p.GoHome(r.env.Now())
		return gone, events, nil
	})
	require.NoError(t, err)

	_, err = svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{Owner: "erlich"}})

	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "owner", invalid.Field)
}

func TestBoard_ListsTheOverlapsOfOpenTasksAndDropsThemWhenOneIsCancelled(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	create := func(title string, scope ...string) task.TaskView {
		contract := goodContract()
		contract.Title, contract.Scope = title, scope
		view, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project, Contract: contract})
		require.NoError(t, err)
		return view
	}
	wide := create("Wide", "internal/**")
	narrow := create("Narrow", "internal/api/*.go", "cmd/**")
	create("Apart", "docs/**")
	create("Unscoped")

	board, claims, err := r.svc.BoardWithClaims(t.Context())
	require.NoError(t, err)
	require.Len(t, board.Tasks, 4)
	require.False(t, claims.TooMany)
	require.Len(t, claims.Overlaps, 1)
	require.ElementsMatch(t, []string{wide.ID, narrow.ID}, []string{claims.Overlaps[0].First, claims.Overlaps[0].Second})
	require.Len(t, claims.Overlaps[0].Patterns, 1)
	require.ElementsMatch(t, []string{"internal/**", "internal/api/*.go"}, []string{claims.Overlaps[0].Patterns[0].First, claims.Overlaps[0].Patterns[0].Second})

	_, err = r.svc.Cancel(t.Context(), narrow.ID)
	require.NoError(t, err)
	_, claims, err = r.svc.BoardWithClaims(t.Context())
	require.NoError(t, err)
	require.Empty(t, claims.Overlaps)
}

func TestCreateTask_AnOwnerIsRefusedWhenTheEngineHasNoRosterToCheckItAgainst(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{Owner: "erlich"}})

	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "owner", invalid.Field)
	_, err = r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{WorkType: "fix", Size: "M"}})
	require.NoError(t, err, "labels that need no roster still work")
}

func TestBoard_DoesNotComputeClaimsAndTheClaimsPathReportsTooManyForHostileScopes(t *testing.T) {
	r := newRig(t)
	project := r.project(t).ID
	for i := range 9 {
		scope := make([]string, 50)
		for p := range scope {
			segments := make([]string, 22)
			for k := range segments {
				segments[k] = "**"
				if k%2 == 1 {
					segments[k] = "*" + string(rune('a'+(i+k)%26)) + "*" + string(rune('a'+(p+k*3)%26)) + "*"
				}
			}
			scope[p] = strings.Join(segments, "/")
		}
		contract := goodContract()
		contract.Title, contract.Scope = "Hostile", scope
		_, err := r.svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: project, Contract: contract})
		require.NoError(t, err)
	}

	compared := 0
	r.svc.SpyOnClaims(func(tasks []domain.Task, stop func() bool) domain.ClaimsReport {
		compared++
		return domain.ClaimsUntil(tasks, stop)
	})

	board, err := r.svc.Board(t.Context())
	require.NoError(t, err)
	require.Len(t, board.Tasks, 9)
	require.Zero(t, compared, "the shared board read does not compare scopes")

	_, claims, err := r.svc.BoardWithClaims(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, compared)
	require.True(t, claims.TooMany)
	require.Empty(t, claims.Overlaps)
}

func TestCreateTask_AnOwnerMustBeSomeoneWhoCanTakeASingleTask(t *testing.T) {
	r := newRig(t)
	reviewer := domain.NewPersona("gilfoyle", mustName(t, "Gilfoyle"), domain.RoleReviewer)
	svc := r.withFloor(t, floorPersona(t, "dinesh"), reviewer)

	_, err := svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{Owner: "gilfoyle"}})
	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "owner", invalid.Field)

	_, err = svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{Owner: "dinesh"}})
	require.NoError(t, err)
}

func TestCreateTask_ACodeTaskOwnedByALawyerIsRefusedAndAQAEngineerMayOwnIt(t *testing.T) {
	r := newRig(t)
	lawyer := domain.NewPersona("laflamme", mustName(t, "LaFlamme"), domain.RoleLegal)
	tester := domain.NewPersona("jian-yang", mustName(t, "Jian-Yang"), domain.RoleQA)
	svc := r.withFloor(t, floorPersona(t, "dinesh"), lawyer, tester)

	_, err := svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{Owner: "laflamme"}})
	var invalid *domain.ValidationError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, "owner", invalid.Field)
	require.Contains(t, invalid.Reason, "a builder, a QA engineer, a devops engineer or a UX designer")

	_, err = svc.CreateTask(t.Context(), task.CreateTaskInput{ProjectID: r.project(t).ID, Contract: goodContract(), Labels: domain.TaskLabelsInput{Owner: "jian-yang"}})
	require.NoError(t, err)
}

func mustName(t *testing.T, text string) domain.Name {
	t.Helper()
	name, err := domain.ParseName(text)
	require.NoError(t, err)
	return name
}

func TestBoard_NeverComparesScopesAndTheClaimsPathComparesOnce(t *testing.T) {
	r := newRig(t)
	r.draft(t)
	calls := 0
	r.svc.SpyOnClaims(func(tasks []domain.Task, _ func() bool) domain.ClaimsReport {
		calls++
		return domain.ClaimsReport{}
	})

	_, err := r.svc.Board(t.Context())
	require.NoError(t, err)
	require.Zero(t, calls, "the shared board read compares nothing")

	_, _, err = r.svc.BoardWithClaims(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, calls)
}

func TestBoardWithClaims_ASupersededReadStopsTheComparisonAndReturnsTheCancellation(t *testing.T) {
	r := newRig(t)
	r.draft(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r.svc.SpyOnClaims(func(_ []domain.Task, stop func() bool) domain.ClaimsReport {
		return domain.ClaimsReport{Stopped: stop()}
	})

	_, _, err := r.svc.BoardWithClaims(ctx)

	require.ErrorIs(t, err, context.Canceled)
}
