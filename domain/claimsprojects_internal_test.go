package domain

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func projectBoard(t *testing.T, projects, perProject int, scopeOf func(project, task int) []string) []Task {
	t.Helper()
	var tasks []Task
	for p := range projects {
		project, err := ParseProjectID(fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", p+1))
		require.NoError(t, err)
		for i := range perProject {
			id, err := ParseTaskID(fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i*projects+p+1))
			require.NoError(t, err)
			contract, err := ParseContract(ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}, Scope: scopeOf(p, i)})
			require.NoError(t, err)
			task, _ := CreateTask(id, project, contract, time.Time{})
			tasks = append(tasks, task)
		}
	}
	return tasks
}

func TestClaims_ABoardOfManyProjectsPaysForNoPairAcrossTwoProjects(t *testing.T) {
	scopeOf := func(project, task int) []string {
		return []string{fmt.Sprintf("p%d/**", project), fmt.Sprintf("p%d/t%d/*.go", project, task%2), fmt.Sprintf("p%d/*_test.go", project)}
	}
	whole := projectBoard(t, 12, 4, scopeOf)
	wholeReport, wholeWork := claimsWithin(whole, nil, ClaimsWorkLimit)

	byProject := map[ProjectID][]Task{}
	for _, task := range whole {
		byProject[task.project] = append(byProject[task.project], task)
	}
	sum := 0
	for _, tasks := range byProject {
		_, work := claimsWithin(tasks, nil, ClaimsWorkLimit)
		sum += work
	}

	require.Equal(t, sum, wholeWork, "the whole board costs what its projects cost alone")
	require.NotEmpty(t, wholeReport.Overlaps)
	projectOf := map[TaskID]ProjectID{}
	for _, task := range whole {
		projectOf[task.id] = task.project
	}
	for _, o := range wholeReport.Overlaps {
		require.Equal(t, projectOf[o.First], projectOf[o.Second])
	}
}

func TestClaims_ManyProjectsWithOneTaskEachCostOneParseAndNoPair(t *testing.T) {
	tasks := projectBoard(t, 3000, 1, func(project, _ int) []string { return []string{"shared/**"} })

	report, work := claimsWithin(tasks, nil, ClaimsWorkLimit)

	require.Empty(t, report.Overlaps)
	require.False(t, report.TooMany)
	require.Equal(t, len("shared/**")+1, work, "the pattern is parsed once and no pair of tasks is looked at")
}

func TestClaims_RandomBoardsOfSeveralProjectsGiveTheAnswerOfComparingEveryPairOfOneProject(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 8))
	pool := []string{"src/a.go", "src/b.go", "docs/x.md", "src/**", "docs/*.md", "**/*.go", "src/c/*", "lib/**", "x/y/z", "[a-c]/*"}
	for round := range 200 {
		count := 2 + rng.IntN(9)
		projects := 1 + rng.IntN(4)
		tasks := make([]Task, count)
		for i := range tasks {
			text := make([]string, 1+rng.IntN(5))
			for p := range text {
				text[p] = pool[rng.IntN(len(pool))]
			}
			project, err := ParseProjectID(fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", rng.IntN(projects)+1))
			require.NoError(t, err)
			id, err := ParseTaskID(fmt.Sprintf("%08d-1d4e-4f50-8a9b-0c1d2e3f4a5b", i+1))
			require.NoError(t, err)
			contract, err := ParseContract(ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}, Scope: text})
			require.NoError(t, err)
			tasks[i], _ = CreateTask(id, project, contract, time.Time{})
		}

		got := Claims(tasks)

		sorted := slices.Clone(tasks)
		slices.SortFunc(sorted, func(a, b Task) int { return cmp.Compare(a.id, b.id) })
		var want []Overlap
		for i, first := range sorted {
			for _, second := range sorted[i+1:] {
				if first.project != second.project {
					continue
				}
				var pairs []PatternPair
				seenFirst := map[string]bool{}
				for _, a := range first.contract.scope {
					if seenFirst[a.text] {
						continue
					}
					seenFirst[a.text] = true
					seenSecond := map[string]bool{}
					for _, b := range second.contract.scope {
						if seenSecond[b.text] {
							continue
						}
						seenSecond[b.text] = true
						if a.Overlaps(b) {
							pairs = append(pairs, PatternPair{First: a, Second: b})
						}
					}
				}
				if len(pairs) == 0 {
					continue
				}
				shown := pairs[:min(len(pairs), ClaimsPairsPerTask)]
				want = append(want, Overlap{First: first.id, Second: second.id, Pairs: shown, More: len(pairs) - len(shown)})
			}
		}
		require.False(t, got.TooMany, "round %d", round)
		require.Equal(t, len(want), len(got.Overlaps), "round %d", round)
		for k := range want {
			require.Equal(t, want[k].First, got.Overlaps[k].First, "round %d", round)
			require.Equal(t, want[k].Second, got.Overlaps[k].Second, "round %d", round)
			require.True(t, slices.Equal(want[k].Pairs, got.Overlaps[k].Pairs), "round %d", round)
			require.Equal(t, want[k].More, got.Overlaps[k].More, "round %d", round)
		}
	}
}
