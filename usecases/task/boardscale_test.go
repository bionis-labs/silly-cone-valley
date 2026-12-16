package task_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func BenchmarkBoard(b *testing.B) {
	for _, tasks := range []int{500, 2000} {
		b.Run(fmt.Sprintf("%d_tasks", tasks), func(b *testing.B) {
			store, err := sqlite.Open(b.Context(), b.TempDir()+"/engine.db")
			require.NoError(b, err)
			b.Cleanup(func() { _ = store.Close() })
			base, err := domain.ParseGitHash(commitA)
			require.NoError(b, err)
			svc := task.New(store, &fakeRepositories{base: base}, &counterEnv{now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)})
			project, err := svc.AddProject(b.Context(), task.AddProjectInput{Name: "Scale", Repository: "/home/me/repo", BaseBranch: "main"})
			require.NoError(b, err)
			for n := range tasks {
				view, err := svc.CreateTask(b.Context(), task.CreateTaskInput{ProjectID: project.ID, Contract: goodContract()})
				require.NoError(b, err)
				for edit := range 3 + n%5 {
					contract := goodContract()
					contract.Objective = fmt.Sprintf("Requests over 100 per minute get HTTP 429, edit %d.", edit)
					_, err = svc.EditTask(b.Context(), task.EditTaskInput{TaskID: view.ID, Contract: contract})
					require.NoError(b, err)
				}
			}
			b.ResetTimer()
			for b.Loop() {
				view, err := svc.Board(b.Context())
				require.NoError(b, err)
				require.Len(b, view.Tasks, tasks)
			}
		})
	}
}
