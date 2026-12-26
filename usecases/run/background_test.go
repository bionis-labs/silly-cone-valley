package run_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (s *fakeSession) StopBackground(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backgroundStops = append(s.backgroundStops, id)
	return nil
}

func TestBackground_WhatKeepsRunningIsRecordedScrubbedAndCanBeStoppedOnce(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	started := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	listed := func() []domain.BackgroundWork {
		live, held, err := r.svc.LiveOf(t.Context(), "erlich")
		require.NoError(t, err)
		require.True(t, held)
		return live.Background
	}

	session.emit(run.BackgroundChanged{Work: []domain.BackgroundWork{{ID: "b1", Description: "API_KEY=hunter2 npm run dev", StartedAt: started}}})
	eventually.Until(t, func() bool { return len(listed()) == 1 }, 5*time.Second, 5*time.Millisecond)

	want := []domain.BackgroundWork{{ID: "b1", Description: "API_KEY=[secret] npm run dev", StartedAt: started}}
	require.Equal(t, want, listed())
	eventually.Until(t, func() bool { return len(eventsOf[domain.RunBackgroundChanged](r.history(t, view.ID))) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.ErrorIs(t, r.svc.StopBackground(t.Context(), view.ID, "b2"), domain.ErrConflict)
	require.NoError(t, r.svc.StopBackground(t.Context(), view.ID, "b1"))
	session.mu.Lock()
	require.Equal(t, []string{"b1"}, session.backgroundStops)
	session.mu.Unlock()

	session.emit(run.BackgroundChanged{})
	eventually.Until(t, func() bool { return len(listed()) == 0 }, 5*time.Second, 5*time.Millisecond)
	require.ErrorIs(t, r.svc.StopBackground(t.Context(), view.ID, "b1"), domain.ErrConflict)
}

func TestStartIn_OnlyARunThatTakesMessagesGivesWayToThem(t *testing.T) {
	for name, forTask := range map[string]bool{"a task": true, "a review": false} {
		r := newRig(t)
		req := regularTaskRequest()
		req.Task.ForTask = forTask

		_, err := r.svc.StartIn(t.Context(), req)

		require.NoError(t, err)
		require.Equal(t, forTask, r.rt.last().spec.YieldsToMessages, name)
	}
}

func TestSessionPrompt_OnlyAClaudeRunThatTakesMessagesIsToldToRunSlowCommandsInTheBackground(t *testing.T) {
	for name, forTask := range map[string]bool{"a task": true, "a review": false} {
		r := newRig(t)
		req := regularTaskRequest()
		req.Task.ForTask = forTask

		_, err := r.svc.StartIn(t.Context(), req)

		require.NoError(t, err)
		require.Equal(t, forTask, strings.Contains(r.rt.last().spec.Prompt, domain.BackgroundGuidance), name)
	}
}
