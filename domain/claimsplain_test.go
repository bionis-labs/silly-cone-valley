package domain_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestClaims_TwoHundredTasksWithUniquePlainFilesAreComparedInFullAndFindNothing(t *testing.T) {
	tasks := make([]domain.Task, 200)
	for i := range tasks {
		scope := make([]string, 5)
		for p := range scope {
			scope[p] = fmt.Sprintf("internal/pkg%d/file_%d_%d.go", i%17, i, p)
		}
		tasks[i] = scopedTask(t, fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1), projectUID, scope...)
	}

	report := domain.Claims(tasks)

	require.False(t, report.TooMany)
	require.False(t, report.Stopped)
	require.Empty(t, report.Overlaps)
}

func TestClaims_PlainFilesAndGlobsGiveTheSameAnswerAsComparingEveryPair(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 34))
	pool := []string{"src/a.go", "src/b.go", "src/c/d.go", "docs/x.md", "docs/y.md", "src/**", "docs/*.md", "**/*.go", "src/c/*", "lib/**", "src/a.go", "x/y/z"}
	for round := range 200 {
		count := 2 + rng.IntN(6)
		tasks := make([]domain.Task, count)
		scopes := make([][]domain.PathPattern, count)
		for i := range tasks {
			text := make([]string, 1+rng.IntN(8))
			for p := range text {
				text[p] = pool[rng.IntN(len(pool))]
			}
			tasks[i] = scopedTask(t, fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1), projectUID, text...)
			seen := map[string]bool{}
			for _, p := range text {
				if !seen[p] {
					seen[p] = true
					scopes[i] = append(scopes[i], pattern(t, p))
				}
			}
		}

		report := domain.Claims(tasks)

		require.False(t, report.TooMany, "round %d", round)
		next := 0
		for i := range tasks {
			for j := i + 1; j < count; j++ {
				var want []domain.PatternPair
				for _, a := range scopes[i] {
					for _, b := range scopes[j] {
						if a.Overlaps(b) {
							want = append(want, domain.PatternPair{First: a, Second: b})
						}
					}
				}
				if len(want) == 0 {
					continue
				}
				require.Less(t, next, len(report.Overlaps), "round %d: missing the pair of tasks %d and %d", round, i, j)
				got := report.Overlaps[next]
				next++
				require.Equal(t, tasks[i].ID(), got.First, "round %d", round)
				require.Equal(t, tasks[j].ID(), got.Second, "round %d", round)
				shown := want[:min(len(want), domain.ClaimsPairsPerTask)]
				require.True(t, slices.Equal(shown, got.Pairs), "round %d tasks %d and %d: %v against %v", round, i, j, shown, got.Pairs)
				require.Equal(t, len(want)-len(shown), got.More, "round %d", round)
			}
		}
		require.Len(t, report.Overlaps, next, "round %d: no pair of tasks that does not overlap is reported", round)
	}
}
