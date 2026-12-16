package gitrepo_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

func engineMerge(t *testing.T, f fixture, root string, wt worktree, uid, title string) integrate.MergeResult {
	t.Helper()
	req := f.mergeRequest(t, root, wt, uid)
	req.Message = "Merge task " + uid + ": " + title
	res, err := f.tryMerge(t, req)
	require.NoError(t, err)
	require.False(t, res.Conflicted())
	return res
}

func editLine(t *testing.T, dir, name string, line int, text string) {
	t.Helper()
	rows := strings.Split(gitIn(t, dir, "show", "HEAD:"+name), "\n")
	rows[line-1] = text
	write(t, dir, name, strings.Join(rows, "\n")+"\n")
}

type threeMerges struct {
	f        fixture
	root     string
	goal     domain.GoalID
	base     domain.GitHash
	tip      domain.GitHash
	a, b, c  integrate.MergeResult
	idA, idB domain.TaskID
	idC      domain.TaskID
}

func mergeThree(t *testing.T, messageOfB func(uid string) string) threeMerges {
	t.Helper()
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	c := f.goalTask(t, taskCUID, root, goal, base)
	editLine(t, a.Root, "src/x.go", 1, "changed by a")
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	write(t, b.Root, "src/b.go", "package b\n")
	commitAll(t, b.Root, "task b")
	editLine(t, c.Root, "src/x.go", 15, "changed by c")
	write(t, c.Root, "README.md", "hello from c\n")
	commitAll(t, c.Root, "task c")
	m := threeMerges{f: f, root: root, goal: goal, base: base}
	m.a = engineMerge(t, f, root, a, taskAUID, "Build a")
	req := f.mergeRequest(t, root, b, taskBUID)
	req.Message = messageOfB(taskBUID)
	res, err := f.tryMerge(t, req)
	require.NoError(t, err)
	m.b = res
	m.c = engineMerge(t, f, root, c, taskCUID, "Build c: with a colon")
	m.tip = f.tip(t, root, goal).Commit()
	m.idA, m.idB, m.idC = taskIDOf(t, taskAUID), taskIDOf(t, taskBUID), taskIDOf(t, taskCUID)
	return m
}

func taskIDOf(t *testing.T, uid string) domain.TaskID {
	t.Helper()
	id, err := domain.ParseTaskID(uid)
	require.NoError(t, err)
	return id
}

func engineMessage(uid string) string { return "Merge task " + uid + ": Build b" }

func TestMergedTasks_FindsTheMergesThatChangedAPathNewestFirstWithTheConflictingPathsEachTouched(t *testing.T) {
	m := mergeThree(t, engineMessage)

	got, err := m.f.git.MergedTasks(t.Context(), m.root, m.base, m.tip, []string{"src/x.go", "README.md", "src/a.go"})

	require.NoError(t, err)
	require.Equal(t, []integrate.MergedTask{
		{ID: m.idC, Paths: []string{"README.md", "src/x.go"}},
		{ID: m.idA, Paths: []string{"src/a.go", "src/x.go"}},
	}, got, "the newest merge first, B changed none of these paths")
}

func TestMergedTasks_ADefaultPathLimitedLogMissesTheMergeThatTookItsTaskSidesTreeAndFirstParentFindsIt(t *testing.T) {
	m := mergeThree(t, engineMessage)

	defaultLog := gitIn(t, m.root, "log", "--merges", "--format=%H", m.base.String()+".."+m.tip.String(), "--", "src/a.go")
	got, err := m.f.git.MergedTasks(t.Context(), m.root, m.base, m.tip, []string{"src/a.go"})

	require.Empty(t, defaultLog, "git's history simplification drops a merge whose tree equals its task side")
	require.NoError(t, err)
	require.Equal(t, []integrate.MergedTask{{ID: m.idA, Paths: []string{"src/a.go"}}}, got)
}

func TestMergedTasks_AMergeThatWasCleanOnThePathIsNotFoundAndAPathNoMergeTouchedFindsNone(t *testing.T) {
	m := mergeThree(t, engineMessage)

	onlyB, err := m.f.git.MergedTasks(t.Context(), m.root, m.base, m.tip, []string{"src/b.go"})
	require.NoError(t, err)
	none, err := m.f.git.MergedTasks(t.Context(), m.root, m.base, m.tip, []string{"nothing.txt"})
	require.NoError(t, err)
	noPaths, err := m.f.git.MergedTasks(t.Context(), m.root, m.base, m.tip, nil)
	require.NoError(t, err)

	require.Equal(t, []integrate.MergedTask{{ID: m.idB, Paths: []string{"src/b.go"}}}, onlyB)
	require.Empty(t, none)
	require.Empty(t, noPaths)
}

func TestMergedTasks_OnlyTheMergesBetweenTheTwoCommitsCountAndOnlyEngineMessagesNameATask(t *testing.T) {
	m := mergeThree(t, func(uid string) string { return "Merge branch 'b' into the goal, " + uid })
	afterA := gitIn(t, m.root, "rev-parse", m.tip.String()+"^1^1")
	from, err := domain.ParseGitHash(afterA)
	require.NoError(t, err)

	got, err := m.f.git.MergedTasks(t.Context(), m.root, from, m.tip, []string{"src/b.go", "src/x.go"})

	require.NoError(t, err)
	require.Equal(t, []integrate.MergedTask{{ID: m.idC, Paths: []string{"src/x.go"}}}, got, "A is before the range, B's message names no task")
}

func TestMergedTasks_PathsThatLookLikeGitMagicAreMatchedLiterally(t *testing.T) {
	m := mergeThree(t, engineMessage)

	got, err := m.f.git.MergedTasks(t.Context(), m.root, m.base, m.tip, []string{"src/*.go", ":(top)README.md", "../outside"})

	require.NoError(t, err)
	require.Empty(t, got)
}

func TestMergedTasks_FromTheForkPointOfAConflictedTaskBlamesOnlyTheMergesItDoesNotHold(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	editLine(t, a.Root, "src/x.go", 1, "changed by a")
	editLine(t, a.Root, "src/gone.go", 1, "changed by a")
	commitAll(t, a.Root, "task a")
	engineMerge(t, f, root, a, taskAUID, "Build a")
	afterA := f.tip(t, root, goal).Commit()
	stuck := f.goalTask(t, taskCUID, root, goal, afterA)
	b := f.goalTask(t, taskBUID, root, goal, afterA)
	c := f.goalTask(t, "4d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", root, goal, afterA)
	editLine(t, stuck.Root, "src/x.go", 10, "changed by the stuck task")
	editLine(t, stuck.Root, "src/gone.go", 3, "changed by the stuck task")
	commitAll(t, stuck.Root, "the stuck task")
	editLine(t, b.Root, "src/x.go", 10, "changed by b")
	commitAll(t, b.Root, "task b")
	editLine(t, c.Root, "src/gone.go", 3, "changed by c")
	commitAll(t, c.Root, "task c")
	engineMerge(t, f, root, b, taskBUID, "Build b")
	engineMerge(t, f, root, c, "4d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", "Build c")
	tip := f.tip(t, root, goal).Commit()

	conflicted, err := f.git.Merge(t.Context(), f.mergeRequest(t, root, stuck, taskCUID))

	require.NoError(t, err)
	require.True(t, conflicted.Conflicted())
	require.Equal(t, []string{"src/gone.go", "src/x.go"}, conflicted.Conflicts)
	require.Equal(t, afterA, conflicted.ForkPoint, "the commit the stuck task and the goal tip meet at")
	fromTheRoot, err := f.git.MergedTasks(t.Context(), root, base, tip, conflicted.Conflicts)
	require.NoError(t, err)
	require.Equal(t, taskIDOf(t, taskAUID), fromTheRoot[len(fromTheRoot)-1].ID, "from the goal's root base the earliest task is in the list, and it touched the most paths")
	got, err := f.git.MergedTasks(t.Context(), root, conflicted.ForkPoint, tip, conflicted.Conflicts)
	require.NoError(t, err)
	require.Equal(t, []integrate.MergedTask{
		{ID: taskIDOf(t, "4d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"), Paths: []string{"src/gone.go"}},
		{ID: taskIDOf(t, taskBUID), Paths: []string{"src/x.go"}},
	}, got, "only the tasks the stuck task does not hold, so the first task is not blamed")
}

func TestMergedTasks_APathWithAControlCharacterCannotSplitARecordOrBeBlamed(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/odd\x01name.go", "package odd\n")
	editLine(t, a.Root, "src/x.go", 1, "changed by a")
	commitAll(t, a.Root, "task a")
	engineMerge(t, f, root, a, taskAUID, "Build a")
	tip := f.tip(t, root, goal).Commit()

	got, err := f.git.MergedTasks(t.Context(), root, base, tip, []string{"src/odd\x01name.go", "src/x.go"})

	require.NoError(t, err)
	require.Equal(t, []integrate.MergedTask{{ID: taskIDOf(t, taskAUID), Paths: []string{"src/x.go"}}}, got)
}
