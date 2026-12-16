package domain_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func hostileScope(task, pattern int) string {
	segments := make([]string, 22)
	for i := range segments {
		switch {
		case i%2 == 0:
			segments[i] = "**"
		default:
			segments[i] = fmt.Sprintf("*%c*%c*", 'a'+rune((task+i)%26), 'a'+rune((pattern+i*3)%26))
		}
	}
	return strings.Join(segments, "/")
}

func hostileTasks(t *testing.T, count, patterns int) []domain.Task {
	t.Helper()
	tasks := make([]domain.Task, count)
	for i := range tasks {
		scope := make([]string, patterns)
		for p := range scope {
			scope[p] = hostileScope(i, p)
		}
		tasks[i] = scopedTask(t, fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1), projectUID, scope...)
	}
	return tasks
}

func TestClaims_HostileScopesWithinTheContractLimitsStopAtTheWorkLimitFastAndSayTooMany(t *testing.T) {
	tasks := hostileTasks(t, 20, 50)

	report := domain.Claims(tasks)

	require.True(t, report.TooMany)
	require.Empty(t, report.Overlaps, "a comparison that was cut short reports nothing, so no mark is half right")
	again := domain.Claims(tasks)
	require.Equal(t, report, again, "the cut is by work done, not by time, so it falls in the same place every call")
}

func TestClaims_AnOrdinaryBoardOfManyTasksIsComparedInFull(t *testing.T) {
	tasks := make([]domain.Task, 0, 120)
	for i := range 120 {
		scope := []string{fmt.Sprintf("module%d/**", i%40), fmt.Sprintf("docs/chapter%d/*.md", i), fmt.Sprintf("internal/api/file%d.go", i)}
		tasks = append(tasks, scopedTask(t, fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1), projectUID, scope...))
	}

	report := domain.Claims(tasks)

	require.False(t, report.TooMany)
	require.Len(t, report.Overlaps, 120, "forty groups of three tasks that share a module")
}

func manyStars(count int) []string {
	scope := make([]string, count)
	for i := range scope {
		scope[i] = "src/" + strings.Repeat("*", i+1)
	}
	return scope
}

func TestClaims_ATaskPairShowsAtMostFivePatternPairsAndCountsTheRest(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, manyStars(50)...)
	b := scopedTask(t, claimsTaskB, projectUID, manyStars(50)...)

	report := domain.Claims([]domain.Task{a, b})

	require.False(t, report.TooMany)
	require.Len(t, report.Overlaps, 1)
	require.Len(t, report.Overlaps[0].Pairs, domain.ClaimsPairsPerTask)
	require.Equal(t, 50*50-domain.ClaimsPairsPerTask, report.Overlaps[0].More)
}

func TestClaims_APatternRepeatedInOneScopeCountsOnce(t *testing.T) {
	a := scopedTask(t, claimsTaskA, projectUID, "src/**", "src/**", "src/**")
	b := scopedTask(t, claimsTaskB, projectUID, "src/x.go", "src/x.go")

	report := domain.Claims([]domain.Task{a, b})

	require.Len(t, report.Overlaps, 1)
	require.Len(t, report.Overlaps[0].Pairs, 1)
	require.Zero(t, report.Overlaps[0].More)
}

func TestClaims_MoreOverlappingTaskPairsThanTheCapAreTooMany(t *testing.T) {
	tasks := make([]domain.Task, 70)
	for i := range tasks {
		tasks[i] = scopedTask(t, fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1), projectUID, "**")
	}

	report := domain.Claims(tasks)

	require.True(t, report.TooMany, "70 tasks that all claim everything are 2415 overlapping pairs, and the cap is %d", domain.ClaimsMaxTaskPairs)
	require.Empty(t, report.Overlaps)
	require.False(t, domain.Claims(tasks[:60]).TooMany, "60 of them are 1770 pairs, which fit")
	require.Len(t, domain.Claims(tasks[:60]).Overlaps, 1770)
}

func TestClaims_AStopRequestEndsTheComparisonAndIsNotReportedAsTooMany(t *testing.T) {
	tasks := hostileTasks(t, 20, 50)
	asked := 0

	report := domain.ClaimsUntil(tasks, func() bool {
		asked++
		return true
	})

	require.True(t, report.Stopped)
	require.False(t, report.TooMany)
	require.Empty(t, report.Overlaps)
	require.Equal(t, 1, asked, "it asks once and stops at the first yes")
	require.False(t, domain.ClaimsUntil(tasks[:2], func() bool { return false }).Stopped)
}
