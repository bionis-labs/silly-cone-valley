package domain

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func boardOf(t *testing.T, count int, scopeOf func(task int) []string) []Task {
	t.Helper()
	project, err := ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	tasks := make([]Task, count)
	for i := range tasks {
		id, err := ParseTaskID(fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1))
		require.NoError(t, err)
		contract, err := ParseContract(ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}, Scope: scopeOf(i)})
		require.NoError(t, err)
		tasks[i], _ = CreateTask(id, project, contract, time.Time{})
	}
	return tasks
}

var realisticDirs = []string{"internal/api", "internal/store", "domain", "usecases/task", "drivers/httpapi", "frontend/src/views", "docs/design"}

func uniqueFiles(perTask int) func(task int) []string {
	return func(task int) []string {
		scope := make([]string, perTask)
		for p := range scope {
			scope[p] = fmt.Sprintf("%s/file_%d_%d.go", realisticDirs[(task+p)%len(realisticDirs)], task, p)
		}
		return scope
	}
}

func mixedScopes(task int) []string {
	return []string{
		fmt.Sprintf("%s/**", realisticDirs[task%len(realisticDirs)]),
		fmt.Sprintf("%s/*_test.go", realisticDirs[(task+1)%len(realisticDirs)]),
		fmt.Sprintf("docs/design/note-%d.md", task),
		fmt.Sprintf("frontend/src/thing%d.ts", task),
		fmt.Sprintf("frontend/src/thing%d.test.ts", task),
	}
}

func classHeavy(task int) []string {
	scope := make([]string, 50)
	for p := range scope {
		scope[p] = "[" + strings.Repeat(string(rune('a'+task%26)), 198-p) + "]"
	}
	return scope
}

func samePairwiseOverlapping(int) []string {
	scope := make([]string, 50)
	for p := range scope {
		scope[p] = strings.Repeat("x", 118) + "/" + strings.Repeat("*", p+1)
	}
	return scope
}

func hostileStars(task int) []string {
	scope := make([]string, 50)
	for p := range scope {
		segments := make([]string, 22)
		for k := range segments {
			segments[k] = "**"
			if k%2 == 1 {
				segments[k] = fmt.Sprintf("*%c*%c*", 'a'+rune((task+k)%26), 'a'+rune((p+k*3)%26))
			}
		}
		scope[p] = strings.Join(segments, "/")
	}
	return scope
}

func TestClaimsWork_ARealisticBoardIsComparedInFullWithRoomToSpare(t *testing.T) {
	cases := map[string]struct {
		tasks int
		scope func(int) []string
	}{
		"60 tasks x 3 unique files": {60, uniqueFiles(3)},
		"60 tasks x 5 unique files": {60, uniqueFiles(5)},
		"60 tasks x 8 unique files": {60, uniqueFiles(8)},
		"60 tasks x 5 mixed":        {60, mixedScopes},
	}
	for name, c := range cases {
		report, used := claimsWithin(boardOf(t, c.tasks, c.scope), nil, ClaimsWorkLimit)

		require.False(t, report.TooMany, name)
		require.Less(t, used, ClaimsWorkLimit/3, "%s uses a third of the budget at most", name)
	}
}

func TestClaimsWork_TheHostileShapesRunOutOfBudgetQuicklyAndStopWithinASmallCharge(t *testing.T) {
	cases := map[string]struct {
		tasks int
		scope func(int) []string
	}{
		"classes of 200 characters":        {20, classHeavy},
		"identical pairwise overlapping":   {20, samePairwiseOverlapping},
		"stars between double stars":       {20, hostileStars},
		"identical overlapping, many more": {100, samePairwiseOverlapping},
	}
	for name, c := range cases {
		tasks := boardOf(t, c.tasks, c.scope)

		report, used := claimsWithin(tasks, nil, ClaimsWorkLimit)

		require.True(t, report.TooMany, name)
		require.Empty(t, report.Overlaps, name)
		require.Greater(t, used, ClaimsWorkLimit, "%s tripped by running past the limit", name)
		require.Less(t, used, ClaimsWorkLimit+1000, "%s was cut within one charge of the limit", name)
	}
}

func TestClaimsWork_ThePairVisitsOfTheMemoAreChargedToo(t *testing.T) {
	tasks := boardOf(t, 3, samePairwiseOverlapping)

	report, used := claimsWithin(tasks, nil, 1<<40)

	require.False(t, report.TooMany)
	require.GreaterOrEqual(t, used, 3*50*50*ClaimsPairVisitCost, "three task pairs of 2500 visits, memoised or not")
	exact, _ := claimsWithin(tasks, nil, used)
	require.False(t, exact.TooMany, "the work it measured is enough")
	short, _ := claimsWithin(tasks, nil, used-1)
	require.True(t, short.TooMany, "one unit less is not")
}

func TestClaimsWork_TheConstantsArePinned(t *testing.T) {
	require.Equal(t, 2_000_000, ClaimsWorkLimit)
	require.Equal(t, 4, ClaimsPairVisitCost)
	require.Equal(t, 5, ClaimsPairsPerTask)
	require.Equal(t, 2000, ClaimsMaxTaskPairs)
}

func TestClaimsWork_ASearchAndAClassComparisonAreChargedForWhatTheyCost(t *testing.T) {
	big := &budget{left: 1 << 30}
	PathPattern{text: "a"}.overlapsWithin(PathPattern{text: "b"}, big)
	require.GreaterOrEqual(t, 1<<30-big.left, 8, "one search over the paths and one over the letters")

	many := &budget{left: 1 << 30}
	PathPattern{text: "[acegikmoqsuwy]"}.overlapsWithin(PathPattern{text: "[bdfhjlnprtvxz]"}, many)
	require.GreaterOrEqual(t, 1<<30-many.left, 13+13, "a class of thirteen separate ranges costs its ranges to compare")
}

func TestClaimsWork_AComparisonCutShortInsideTheLastPairIsNeverAnEmptyAnswer(t *testing.T) {
	scopes := map[int]string{0: "**/*a*/**/*b*/**/*c*", 1: "x/ya/zb/q/c"}
	tasks := boardOf(t, 2, func(task int) []string { return []string{scopes[task]} })
	full, needed := claimsWithin(tasks, nil, 1<<30)
	require.Len(t, full.Overlaps, 1)

	for limit := needed - 1; limit > needed-200 && limit > 0; limit-- {
		report, _ := claimsWithin(tasks, nil, limit)

		require.True(t, report.TooMany || len(report.Overlaps) > 0, "a budget of %d against the %d needed gave an empty answer that was not too many", limit, needed)
	}
	exact, _ := claimsWithin(tasks, nil, needed)
	require.False(t, exact.TooMany)
	require.Len(t, exact.Overlaps, 1)
}

func TestClaimsWork_AStopRequestIsNoticedWithinTwoHundredFiftySixCharges(t *testing.T) {
	asked := 0
	limit := &budget{left: 1 << 30, stop: func() bool {
		asked++
		return true
	}}

	for charge := 1; charge < stopCheckEvery; charge++ {
		require.True(t, limit.take(1), "charge %d", charge)
	}
	require.Zero(t, asked, "it does not ask before the 256th charge")

	require.False(t, limit.take(1), "the 256th charge asks, and the answer is yes")
	require.Equal(t, 1, asked)
	require.True(t, limit.stopped)
	require.True(t, limit.spent)
}

func TestClaimsWork_ThePatternsAreChargedTheirLengthWhenTheyAreFirstParsed(t *testing.T) {
	short := boardOf(t, 2, func(task int) []string { return []string{[]string{"a", "b"}[task]} })
	long := boardOf(t, 2, func(task int) []string {
		return []string{[]string{"aaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbb"}[task]}
	})

	_, usedShort := claimsWithin(short, nil, 1<<30)
	_, usedLong := claimsWithin(long, nil, 1<<30)

	require.Equal(t, 2+2+1+1, usedShort, "two one-letter patterns: their length plus one each, a task pair, and the one lookup of the first plain file")
	require.Equal(t, 21+21+1+1, usedLong)
}
