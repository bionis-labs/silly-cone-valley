package httpapi

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/linecomments"
)

type commentPayload struct {
	Path  string `json:"path"`
	Side  string `json:"side"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
	Text  string `json:"text"`
}

type taskCommentPayload struct {
	TaskID   string           `json:"task_id"`
	Commit   string           `json:"commit"`
	Comments []commentPayload `json:"comments"`
}

type commentedDTO struct {
	Outcome string `json:"outcome"`
	TaskID  string `json:"task_id"`
	GoalID  string `json:"goal_id"`
}

func (s *Server) commentTask(ctx context.Context, p taskCommentPayload) (any, error) {
	in := linecomments.Input{TaskID: p.TaskID, Commit: p.Commit}
	for _, c := range p.Comments {
		in.Comments = append(in.Comments, domain.LineComment(c))
	}
	sent, err := s.opts.Comments.Send(ctx, in)
	if err != nil {
		return nil, err
	}
	s.shutStaleApprovals(ctx, p.TaskID, sent)
	return commentedDTO{Outcome: string(sent.Outcome), TaskID: sent.TaskID.String(), GoalID: sent.GoalID.String()}, nil
}

const approvalOutdated = "you sent comments on this work, so this approval was closed"

func (s *Server) shutStaleApprovals(ctx context.Context, commented string, sent linecomments.Result) {
	err := s.opts.Confirmations.Shut(ctx, func(c domain.Confirmation) bool {
		goalID, taskID := confirmationTarget(c)
		return taskID == commented || sent.Outcome == domain.CommentsToGoal && goalID == sent.GoalID.String()
	}, approvalOutdated)
	if err != nil {
		s.opts.Logger.Warn("httpapi: an approval could not be closed after comments were sent", "task", commented, "error", err)
	}
}
