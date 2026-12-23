package city_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

var clock = time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)

func hash(t *testing.T, label string) domain.GitHash {
	t.Helper()
	padded := fmt.Sprintf("%x", label)
	got, err := domain.ParseGitHash((padded + strings.Repeat("0", 40))[:40])
	require.NoError(t, err)
	return got
}

type gitFake struct {
	mu          sync.Mutex
	head        domain.GitHash
	headErr     error
	dirtyErr    error
	prefix      string
	committed   map[[2]domain.GitHash][]city.Change
	uncommitted map[string][]city.Change
	walked      []city.File
	committedIn []string
	stuck       bool
	broken      map[string]error
}

func (g *gitFake) HeadOf(context.Context, string) (domain.GitHash, error) { return g.head, g.headErr }

func (g *gitFake) Within(context.Context, string) (string, error) { return g.prefix, nil }

func (g *gitFake) Uncommitted(ctx context.Context, dir string, base domain.GitHash) ([]city.Change, error) {
	if g.stuck {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if dir == "/work/repo" && g.dirtyErr != nil {
		return nil, g.dirtyErr
	}
	if err := g.broken[dir]; err != nil {
		return nil, err
	}
	got, ok := g.uncommitted[dir]
	if !ok && base != g.head {
		return nil, errors.New("no folder there")
	}
	return got, nil
}

func (g *gitFake) Committed(_ context.Context, root string, base, head domain.GitHash) ([]city.Change, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.committedIn = append(g.committedIn, root)
	got, ok := g.committed[[2]domain.GitHash{base, head}]
	if !ok && base != head {
		return nil, errors.New("git does not have that commit")
	}
	return got, nil
}

func (g *gitFake) Tracked(context.Context, string, time.Duration, int) (city.Scan, error) {
	return city.Scan{}, nil
}

func (g *gitFake) Walk(context.Context, string, time.Duration, int) (city.Scan, error) {
	return city.Scan{Files: g.walked}, nil
}

func (g *gitFake) Read(context.Context, string, string, int) (city.FileData, error) {
	return city.FileData{}, nil
}

type folderFake map[domain.TaskID]domain.FolderChanges

func (f folderFake) Folder(_ context.Context, t domain.Task, root domain.Root) (domain.RootSubject, error) {
	changes, ok := f[t.ID()]
	if !ok {
		return domain.RootSubject{}, errors.New("the list is gone")
	}
	return domain.RootSubject{Root: root.ID(), Changes: changes}, nil
}

type boardFake task.Snapshot

func (b *boardFake) Board(context.Context) (task.Snapshot, error) { return task.Snapshot(*b), nil }

type world struct {
	t       *testing.T
	git     *gitFake
	folders folderFake
	board   *boardFake
	project domain.Project
}

func newWorld(t *testing.T) *world {
	t.Helper()
	g := &gitFake{head: hash(t, "head"), committed: map[[2]domain.GitHash][]city.Change{}, uncommitted: map[string][]city.Change{}}
	return &world{t: t, git: g, folders: folderFake{}, project: projectOf(t), board: &boardFake{StateSince: map[domain.TaskID]time.Time{}, GoalSince: map[domain.GoalID]time.Time{}}}
}

type taskIn struct {
	id     string
	goal   string
	state  domain.TaskState
	since  time.Duration
	kind   domain.TaskKind
	base   string
	commit string
	noPin  bool
}

func (w *world) task(in taskIn) domain.Task {
	w.t.Helper()
	s := domain.TaskSnapshot{
		ID: domain.TaskID(in.id), ProjectID: "town", State: in.state, Persona: domain.PersonaID("p-" + in.id), Goal: domain.GoalID(in.goal), Kind: in.kind,
		Contract: domain.ContractRecord{Title: "Task " + in.id, Objective: "Do it.", Criteria: []string{"done"}},
	}
	if in.goal != "" {
		s.Role, s.Size = domain.RoleBuilder, domain.SizeS
	}
	if !in.noPin && in.state != domain.TaskStateDraft {
		base := hash(w.t, "base")
		if in.base != "" {
			base = hash(w.t, in.base)
		}
		s.Attempts = 1
		s.Pin = domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}, {Root: "notes", Commit: base}})
	}
	switch in.state {
	case domain.TaskStateActive:
		s.Run = domain.RunID("run-" + in.id)
	case domain.TaskStateFrozen:
		s.Frozen = "stopped"
	case domain.TaskStateVerifying, domain.TaskStateVerified, domain.TaskStateDone:
		commit := in.commit
		if commit == "" {
			commit = "work-" + in.id
		}
		subject, err := domain.ParseSubject(hash(w.t, commit).String(), hash(w.t, "tree").String())
		require.NoError(w.t, err)
		delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}, {Root: "notes"}})
		require.NoError(w.t, err)
		s.Delivery = delivery
		s.Checklist = []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "seen"}}
	}
	if in.state == domain.TaskStateDone && in.goal == "" {
		branch := domain.TaskID(in.id).Branch()
		s.Landings = []domain.RootLanding{{Root: "repo", Landing: domain.LocalLanding(branch)}}
	}
	got, err := domain.RestoreTask(s)
	require.NoError(w.t, err)
	w.board.Tasks = append(w.board.Tasks, got)
	w.board.StateSince[got.ID()] = clock.Add(-in.since)
	return got
}

func (w *world) goal(id string, state domain.GoalState, since time.Duration, tasks ...string) {
	w.t.Helper()
	s := domain.GoalSnapshot{ID: domain.GoalID(id), ProjectID: "town", Brief: "Build it.", State: state, RootBases: []domain.RootCommit{{Root: "repo", Commit: hash(w.t, "goalbase")}}}
	s.Plan.Rationale = "Because."
	for _, taskID := range tasks {
		s.Tasks = append(s.Tasks, domain.TaskID(taskID))
		s.Plan.Items = append(s.Plan.Items, domain.PlanItemInput{Key: "k" + taskID, Role: "builder", Size: "S", Contract: domain.ContractInput{Title: taskID, Objective: "Do it.", Criteria: []string{"done"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "Because."}})
	}
	got, err := domain.RestoreGoal(s)
	require.NoError(w.t, err)
	w.board.Goals = append(w.board.Goals, got)
	w.board.GoalSince[got.ID()] = clock.Add(-since)
}

func (w *world) committed(base, head string, changes ...city.Change) {
	w.git.committed[[2]domain.GitHash{hash(w.t, base), hash(w.t, head)}] = changes
}

func (w *world) checkout(base string, changes ...city.Change) {
	w.git.committed[[2]domain.GitHash{hash(w.t, base), w.git.head}] = changes
}

func worktree(id string) string { return "/work/repo/.scv/worktrees/" + id }

func (w *world) service() *city.Service {
	return city.New(projects{w.project}, w.git, w.git, func() time.Time { return clock }).WithWork(w.board, w.folders)
}

func (w *world) roots() []city.RootWork {
	w.t.Helper()
	got, err := w.service().WorkOf(w.t.Context(), "town")
	require.NoError(w.t, err)
	return got
}

func (w *world) sites() []city.Site { return w.roots()[0].Sites }

func change(path string, kind domain.ChangeKind, size int64) city.Change {
	return city.Change{Path: path, Kind: kind, Size: size}
}

func site(path string, kind domain.ChangeKind, phase city.Phase, size int64, task string) city.Site {
	return city.Site{Path: path, Kind: kind, Phase: phase, Size: size, Task: domain.TaskID(task), Persona: domain.PersonaID("p-" + task)}
}

func inGoal(s city.Site, goal string) city.Site {
	s.Goal = domain.GoalID(goal)
	return s
}

func paths(sites []city.Site) []string {
	got := []string{}
	for _, s := range sites {
		got = append(got, s.Path)
	}
	return got
}

func TestWorkOf_AnOpenTaskIsASiteInItsWorktree(t *testing.T) {
	for state, want := range map[domain.TaskState]city.Phase{
		domain.TaskStateActive: city.PhaseBuilding, domain.TaskStateReady: city.PhaseBuilding, domain.TaskStateChangesRequested: city.PhaseBuilding, domain.TaskStateFrozen: city.PhaseBuilding,
		domain.TaskStateVerifying: city.PhaseChecking, domain.TaskStateVerified: city.PhaseDone,
	} {
		t.Run(string(state), func(t *testing.T) {
			w := newWorld(t)
			w.task(taskIn{id: "t1", state: state})
			w.git.uncommitted[worktree("t1")] = []city.Change{change("a.go", domain.ChangeAdded, 7)}

			require.Equal(t, []city.Site{site("a.go", domain.ChangeAdded, want, 7, "t1")}, w.sites())
		})
	}
	for name, in := range map[string]taskIn{
		"draft":    {id: "t1", state: domain.TaskStateDraft},
		"no pin":   {id: "t1", state: domain.TaskStateReady, noPin: true},
		"research": {id: "t1", goal: "g1", state: domain.TaskStateActive, kind: domain.KindResearch},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.task(in)
			w.git.uncommitted[worktree("t1")] = []city.Change{change("a.go", domain.ChangeAdded, 7)}

			require.Empty(t, w.sites())
		})
	}
}

func TestWorkOf_AFolderTaskWhoseChecksPassedIsNoSite(t *testing.T) {
	folder := func(t *testing.T) *world {
		w := newWorld(t)
		w.git.walked = []city.File{{Path: "done.md", Size: 5}, {Path: "open.md", Size: 6}}
		w.task(taskIn{id: "t1", state: domain.TaskStateVerified})
		w.folders["t1"] = domain.FolderChanges{Added: []string{"done.md"}, Left: 1}
		return w
	}
	t.Run("alone", func(t *testing.T) {
		root := folder(t).roots()[1]

		require.Empty(t, root.Sites)
		require.False(t, root.Truncated)
	})
	t.Run("beside an open one, which is then the only one", func(t *testing.T) {
		w := folder(t)
		w.task(taskIn{id: "t2", state: domain.TaskStateActive})
		w.folders["t2"] = domain.FolderChanges{Changed: []string{"open.md"}}

		require.Equal(t, []city.Site{site("open.md", domain.ChangeModified, city.PhaseBuilding, 6, "t2")}, w.roots()[1].Sites)
	})
}

func TestWorkOf_ARootInASubfolderIsReadAtThatPlaceInTheWorktree(t *testing.T) {
	w := newWorld(t)
	w.git.prefix = "apps/web/"
	w.task(taskIn{id: "t1", state: domain.TaskStateActive})
	w.git.uncommitted[worktree("t1")+"/apps/web"] = []city.Change{change("a.go", domain.ChangeModified, 1)}

	require.Equal(t, []string{"a.go"}, paths(w.sites()))
}

func TestWorkOf_FinishedWorkFlagsUntilTheCheckoutHasIt(t *testing.T) {
	finished := func(t *testing.T, goalState domain.GoalState) *world {
		w := newWorld(t)
		if goalState == "" {
			w.task(taskIn{id: "t1", state: domain.TaskStateDone})
			w.committed("base", "work-t1", change("new.go", domain.ChangeAdded, 3), change("old.go", domain.ChangeModified, 4), change("gone.go", domain.ChangeDeleted, 0))
			w.checkout("base")
			return w
		}
		w.task(taskIn{id: "t1", goal: "g1", state: domain.TaskStateDone})
		w.goal("g1", goalState, time.Hour, "t1")
		w.committed("base", "work-t1", change("new.go", domain.ChangeAdded, 3), change("old.go", domain.ChangeModified, 4), change("gone.go", domain.ChangeDeleted, 0))
		w.checkout("goalbase")
		return w
	}
	flags := []city.Site{
		site("gone.go", domain.ChangeDeleted, city.PhaseDone, 0, "t1"),
		site("new.go", domain.ChangeAdded, city.PhaseDone, 3, "t1"),
		site("old.go", domain.ChangeModified, city.PhaseDone, 4, "t1"),
	}
	for _, state := range []domain.GoalState{domain.GoalStateRunning, domain.GoalStateReadyToShip, domain.GoalStateShipped} {
		t.Run(string(state), func(t *testing.T) {
			want := []city.Site{}
			for _, s := range flags {
				want = append(want, inGoal(s, "g1"))
			}
			require.Equal(t, want, finished(t, state).sites())
		})
	}
	t.Run("a single task that landed", func(t *testing.T) {
		require.Equal(t, flags, finished(t, "").sites())
	})
	t.Run("the checkout committed another version of one and already deleted the other", func(t *testing.T) {
		w := finished(t, "")
		w.checkout("base", change("old.go", domain.ChangeModified, 9), change("gone.go", domain.ChangeDeleted, 0))

		require.Equal(t, []string{"new.go"}, paths(w.sites()))
	})
	t.Run("the checkout has the new file and edited the old one without committing", func(t *testing.T) {
		w := finished(t, "")
		w.git.uncommitted["/work/repo"] = []city.Change{change("new.go", domain.ChangeAdded, 3), change("old.go", domain.ChangeModified, 8)}

		require.Equal(t, []string{"gone.go"}, paths(w.sites()))
	})
}

func TestWorkOf_ALaterTaskOfTheGoalWins(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t2", goal: "g1", state: domain.TaskStateDone, since: time.Minute, base: "tip"})
	w.task(taskIn{id: "t1", goal: "g1", state: domain.TaskStateDone, since: time.Hour})
	w.goal("g1", domain.GoalStateRunning, time.Hour, "t1", "t2")
	w.committed("base", "work-t1", change("twice.go", domain.ChangeAdded, 3), change("passing.go", domain.ChangeAdded, 1), change("old.go", domain.ChangeModified, 2))
	w.committed("tip", "work-t2", change("twice.go", domain.ChangeModified, 9), change("passing.go", domain.ChangeDeleted, 0), change("old.go", domain.ChangeDeleted, 0))
	w.checkout("goalbase")

	require.Equal(t, []city.Site{
		inGoal(site("old.go", domain.ChangeDeleted, city.PhaseDone, 0, "t2"), "g1"),
		inGoal(site("twice.go", domain.ChangeAdded, city.PhaseDone, 9, "t2"), "g1"),
	}, w.sites())
}

func TestWorkOf_TheFlagEnds(t *testing.T) {
	const day = 24 * time.Hour
	for name, c := range map[string]struct {
		goalState domain.GoalState
		since     time.Duration
		untimed   bool
		lost      bool
		state     domain.TaskState
		want      int
	}{
		"single task inside its time": {since: 14*day - time.Minute, want: 1},
		"single task after 14 days":   {since: 14 * day},
		"single task with no time":    {untimed: true},
		"cancelled task":              {state: domain.TaskStateCancelled},
		"commit unknown to git":       {lost: true},
		"shipped goal inside time":    {goalState: domain.GoalStateShipped, since: 13 * day, want: 1},
		"shipped goal after 14 days":  {goalState: domain.GoalStateShipped, since: 14 * day},
		"shipped goal with no time":   {goalState: domain.GoalStateShipped, untimed: true},
		"running goal is not timed":   {goalState: domain.GoalStateRunning, since: 30 * day, want: 1},
		"cancelled goal":              {goalState: domain.GoalStateCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			in := taskIn{id: "t1", state: domain.TaskStateDone, since: c.since}
			if c.state != "" {
				in.state = c.state
			}
			if c.goalState != "" {
				in.goal = "g1"
			}
			w.task(in)
			if c.goalState != "" {
				w.goal("g1", c.goalState, c.since, "t1")
			}
			if c.untimed {
				clear(w.board.StateSince)
				clear(w.board.GoalSince)
			}
			if !c.lost {
				w.committed("base", "work-t1", change("a.go", domain.ChangeAdded, 1))
			}
			w.checkout("base")
			w.checkout("goalbase")

			require.Len(t, w.sites(), c.want)
		})
	}
}

func TestWorkOf_AWorktreeThatIsGoneLeavesTheOthers(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateActive})
	w.task(taskIn{id: "t2", state: domain.TaskStateActive})
	w.git.uncommitted[worktree("t2")] = []city.Change{change("b.go", domain.ChangeAdded, 1)}

	require.Equal(t, []string{"b.go"}, paths(w.sites()))
}

func TestWorkOf_ACheckoutThatCannotBeReadKeepsTheOpenSitesAndNoFlags(t *testing.T) {
	for name, broken := range map[string]func(*gitFake){
		"no head":            func(g *gitFake) { g.headErr = errors.New("not a repository") },
		"no working changes": func(g *gitFake) { g.dirtyErr = errors.New("the index is broken") },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.task(taskIn{id: "t1", state: domain.TaskStateActive})
			w.task(taskIn{id: "t2", state: domain.TaskStateDone})
			w.git.uncommitted[worktree("t1")] = []city.Change{change("open.go", domain.ChangeAdded, 1)}
			w.committed("base", "work-t2", change("done.go", domain.ChangeAdded, 1))
			w.checkout("base")
			broken(w.git)

			root := w.roots()[0]

			require.Empty(t, root.Commit)
			require.Equal(t, []string{"open.go"}, paths(root.Sites))
		})
	}
}

func TestWorkOf_TheCheckoutsCommitIsTheOneItIsOn(t *testing.T) {
	w := newWorld(t)

	roots := w.roots()

	require.Equal(t, w.git.head.String(), roots[0].Commit)
	require.Empty(t, roots[1].Commit)
}

func TestWorkOf_AFolderIsBuiltInPlace(t *testing.T) {
	folder := func(t *testing.T) *world {
		w := newWorld(t)
		w.git.walked = []city.File{{Path: "new.md", Size: 5}, {Path: "old.md", Size: 6}}
		w.task(taskIn{id: "t1", state: domain.TaskStateActive})
		w.folders["t1"] = domain.FolderChanges{Added: []string{"new.md"}, Removed: []string{"gone.md"}}
		return w
	}
	t.Run("one open task", func(t *testing.T) {
		root := folder(t).roots()[1]

		require.Equal(t, []city.Site{
			site("gone.md", domain.ChangeDeleted, city.PhaseBuilding, 0, "t1"),
			site("new.md", domain.ChangeAdded, city.PhaseBuilding, 5, "t1"),
		}, root.Sites)
		require.False(t, root.Truncated)
	})
	t.Run("two open tasks cannot be told apart", func(t *testing.T) {
		w := folder(t)
		w.task(taskIn{id: "t2", state: domain.TaskStateVerifying})
		w.folders["t2"] = domain.FolderChanges{Added: []string{"new.md"}, Changed: []string{"old.md"}, Left: 1}

		root := w.roots()[1]

		require.Equal(t, []city.Site{
			{Path: "gone.md", Kind: domain.ChangeDeleted, Phase: city.PhaseBuilding},
			{Path: "new.md", Kind: domain.ChangeAdded, Phase: city.PhaseBuilding, Size: 5},
			{Path: "old.md", Kind: domain.ChangeModified, Phase: city.PhaseBuilding, Size: 6},
		}, root.Sites)
		require.True(t, root.Truncated)
	})
	t.Run("a done task gives nothing", func(t *testing.T) {
		w := newWorld(t)
		w.task(taskIn{id: "t1", state: domain.TaskStateDone})
		w.folders["t1"] = domain.FolderChanges{Added: []string{"new.md"}}

		require.Empty(t, w.roots()[1].Sites)
	})
}

func TestWorkOf_OpenWorkWinsOverAFlagAndSkippedPathsAreLeftOut(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateDone, since: time.Hour})
	w.task(taskIn{id: "t2", state: domain.TaskStateActive, since: time.Minute})
	w.task(taskIn{id: "t3", state: domain.TaskStateActive, since: time.Hour})
	w.committed("base", "work-t1", change("same.go", domain.ChangeModified, 1), change("dist/x.js", domain.ChangeAdded, 1), change("flag.go", domain.ChangeAdded, 1))
	w.checkout("base")
	w.git.uncommitted[worktree("t2")] = []city.Change{change("same.go", domain.ChangeModified, 2), change(".github/w.yml", domain.ChangeAdded, 1)}
	w.git.uncommitted[worktree("t3")] = []city.Change{change("same.go", domain.ChangeModified, 3)}

	require.Equal(t, []city.Site{
		site("flag.go", domain.ChangeAdded, city.PhaseDone, 1, "t1"),
		site("same.go", domain.ChangeModified, city.PhaseBuilding, 2, "t2"),
		site("same.go", domain.ChangeModified, city.PhaseBuilding, 3, "t3"),
	}, w.sites())
}

func TestWorkOf_ARootWithTooManySitesKeepsOpenWorkFirst(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateDone})
	w.task(taskIn{id: "t2", state: domain.TaskStateActive, since: time.Hour})
	var finished []city.Change
	for i := range city.MaxSites {
		finished = append(finished, change(fmt.Sprintf("a%05d.go", i), domain.ChangeAdded, 1))
	}
	w.committed("base", "work-t1", finished...)
	w.checkout("base")
	w.git.uncommitted[worktree("t2")] = []city.Change{change("z.go", domain.ChangeAdded, 1)}

	root := w.roots()[0]

	require.True(t, root.Truncated)
	require.Len(t, root.Sites, city.MaxSites)
	require.Equal(t, "z.go", root.Sites[city.MaxSites-1].Path)
	require.True(t, slices.IsSortedFunc(root.Sites, func(a, b city.Site) int { return strings.Compare(a.Path, b.Path) }))
}

func TestWorkOf_AnAnswerAboutTwoCommitsIsReadOnce(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateDone})
	w.committed("base", "work-t1", change("a.go", domain.ChangeAdded, 1))
	w.checkout("base")
	service := w.service()

	for range 3 {
		got, err := service.WorkOf(t.Context(), "town")
		require.NoError(t, err)
		require.Len(t, got[0].Sites, 1)
	}

	require.Len(t, w.git.committedIn, 2)
}

func TestWorkOf_NoTimeLeftIsAnErrorAndNotAShorterList(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateActive})
	w.git.stuck = true
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	got, err := w.service().WorkOf(ctx, "town")

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Empty(t, got)
}

func TestWorkOf_MoreThanFourHundredAnswersAreAllKept(t *testing.T) {
	w := newWorld(t)
	for i := range 450 {
		id := fmt.Sprintf("t%03d", i)
		w.task(taskIn{id: id, state: domain.TaskStateDone, commit: fmt.Sprintf("%03d", i)})
		w.committed("base", fmt.Sprintf("%03d", i), change(id+".go", domain.ChangeAdded, 1))
	}
	w.checkout("base")
	service := w.service()
	_, err := service.WorkOf(t.Context(), "town")
	require.NoError(t, err)
	read := len(w.git.committedIn)

	got, err := service.WorkOf(t.Context(), "town")

	require.NoError(t, err)
	require.Len(t, got[0].Sites, 450)
	require.Len(t, w.git.committedIn, read)
}

func (w *world) logged() (*city.Service, func() []string) {
	var out bytes.Buffer
	service := w.service().WithLogger(slog.New(slog.NewTextHandler(&out, nil)))
	return service, func() []string {
		lines := []string{}
		for line := range strings.Lines(out.String()) {
			lines = append(lines, line)
		}
		out.Reset()
		return lines
	}
}

func (w *world) ask(service *city.Service, times int) {
	w.t.Helper()
	for range times {
		_, err := service.WorkOf(w.t.Context(), "town")
		require.NoError(w.t, err)
	}
}

func TestWorkOf_ATaskThatCannotBeReadIsLoggedOnceUntilItWorksAgain(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateActive})
	w.git.broken = map[string]error{worktree("t1"): errors.New("the worktree is locked")}
	service, lines := w.logged()

	w.ask(service, 3)

	first := lines()
	require.Len(t, first, 2)
	require.Contains(t, strings.Join(first, ""), "level=WARN")
	require.Contains(t, strings.Join(first, ""), "project=town root=repo task=t1")
	require.Contains(t, strings.Join(first, ""), `error="the worktree is locked"`)
	require.Contains(t, strings.Join(first, ""), "root=notes task=t1")

	delete(w.git.broken, worktree("t1"))
	w.git.uncommitted[worktree("t1")] = []city.Change{}
	w.folders["t1"] = domain.FolderChanges{}
	w.ask(service, 1)
	require.Empty(t, lines())

	w.git.broken[worktree("t1")] = errors.New("locked again")
	w.ask(service, 2)
	require.Len(t, lines(), 1)
}

func TestWorkOf_ACheckoutAndAFinishedTaskThatCannotBeReadAreLogged(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateDone})
	service, lines := w.logged()

	w.ask(service, 2)
	lost := lines()
	require.Len(t, lost, 1)
	require.Contains(t, lost[0], "root=repo task=t1")
	require.Contains(t, lost[0], "git does not have that commit")

	w.git.headErr = errors.New("not a repository")
	w.ask(service, 2)
	broken := lines()
	require.Len(t, broken, 1)
	require.Contains(t, broken[0], `root=repo task=""`)
}

func TestWorkOf_ARequestThatRanOutOfTimeLogsNothing(t *testing.T) {
	w := newWorld(t)
	w.task(taskIn{id: "t1", state: domain.TaskStateActive})
	w.git.stuck = true
	service, lines := w.logged()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	_, err := service.WorkOf(ctx, "town")

	require.Error(t, err)
	require.Empty(t, lines())
}
