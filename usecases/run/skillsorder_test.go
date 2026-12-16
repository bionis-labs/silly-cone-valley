package run_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestFinish_TheCopiesAreRemovedBeforeTheRunCanBeResumedSoAResumeNeverLosesItsRestoredCopies(t *testing.T) {
	r, skills := skilledRig(t)
	view, session := r.goLiveRegular(t)
	gate := make(chan struct{})
	skills.gate, skills.entered = gate, make(chan struct{})
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(gate) }) })

	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(view.ID): skilledRequest().Task}})
	session.crash(137)
	<-skills.entered

	_, err := r.svc.Resume(t.Context(), view.ID)
	require.ErrorIs(t, err, run.ErrRunBusy, "the run is still held while its copies are being removed")
	release.Do(func() { close(gate) })
	eventually.Until(t, func() bool {
		_, err := r.svc.Resume(t.Context(), view.ID)
		return err == nil
	}, 5*time.Second, 10*time.Millisecond, "the run resumes once its copies are gone")
	require.NotEmpty(t, skills.restored())
}
