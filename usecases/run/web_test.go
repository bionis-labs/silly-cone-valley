package run_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestResume_ARunComesBackWithTheToolListItsServiceRebuilds(t *testing.T) {
	r := newRig(t)
	interrupted := confinedIn(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaab", "/data/ws/research-1")
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{interrupted.ID(): {Tools: []string{"WebSearch"}}}})

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())
	require.NoError(t, err)

	require.Equal(t, []string{"WebSearch"}, r.rt.last().spec.Tools)
}
