package land_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/linecomments"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type commenting struct {
	linecomments.Goals
	sent  int
	while func()
}

func (c *commenting) Review(context.Context, string) (task.ReviewView, error) {
	return task.ReviewView{Commit: commitB, Text: "--- a/x.go\n+++ b/x.go\n@@ -0,0 +1 @@\n+one\n"}, nil
}

func (c *commenting) SetReview(context.Context, task.SetReviewInput) (task.TaskView, error) {
	return task.TaskView{}, nil
}

func (c *commenting) SendBack(context.Context, domain.TaskID, string, []domain.LineComment) error {
	c.sent++
	if c.while != nil {
		c.while()
	}
	return nil
}

func (c *commenting) SubmitOnPullRequest(context.Context, string, string) (goal.GoalView, error) {
	return goal.GoalView{}, nil
}

func (r *rig) comment(t *testing.T, c *commenting) error {
	t.Helper()
	_, err := linecomments.New(r.store, c, c, c).WithPushes(r.svc).Send(t.Context(), linecomments.Input{
		TaskID: taskUID, Commit: commitB,
		Comments: []domain.LineComment{{Path: "x.go", Side: "new", Line: 1, Quote: "one", Text: "Keep it"}},
	})
	return err
}

func TestHold_CommentsSentWhileAPushRunsAreRefused(t *testing.T) {
	r := newRig(t)
	r.lander.gate = make(chan struct{})
	r.lander.entered = make(chan struct{}, 2)
	pushed := make(chan error, 1)
	go func() {
		_, err := r.svc.Approve(context.Background(), taskUID, "")
		pushed <- err
	}()
	<-r.lander.entered
	c := &commenting{}

	err := r.comment(t, c)

	require.ErrorContains(t, err, "this work is being pushed right now, so wait for the push to finish")
	require.Zero(t, c.sent)
	close(r.lander.gate)
	require.NoError(t, <-pushed)
}

func TestHold_APushAskedWhileCommentsAreBeingSentIsRefused(t *testing.T) {
	r := newRig(t)
	var pushing error
	c := &commenting{while: func() { _, pushing = r.svc.Approve(t.Context(), taskUID, "") }}

	require.NoError(t, r.comment(t, c))

	require.ErrorIs(t, pushing, domain.ErrConflict)
	require.Empty(t, r.lander.reqs)
	_, err := r.svc.Approve(t.Context(), taskUID, "")
	require.NoError(t, err, "the hold is given back")
}
