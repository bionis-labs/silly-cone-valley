package mcpgateway

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const (
	pullWorkName   = "pull_request_work"
	pullWorkSchema = `{"type":"object","additionalProperties":false,"properties":{"address":{"type":"string","description":"https://github.com/owner/repository/pull/12"},"brief":{"type":"string","description":"What to fix on this pull request."}},"required":["address","brief"]}`
	pullWorkText   = "Have a persona fix something on one of the owner's own open pull requests. Give the address of the pull request and a brief of what to fix, such as a red check, a change a reviewer asked for or a merge conflict. " +
		"The engine opens a goal on the pull request's own branch instead of a new one: the usual planning and the owner's plan approval come first, then the work is pushed to that pull request. " +
		"It is refused for a pull request that is closed, not the owner's, from a fork, or in a repository that no project has."
	pullWorkRefusedText = "The owner has not let the host act on their pull requests yet. Tell the owner what you found and ask them instead; they can allow it in the pull request watch settings."
)

type PullWorker interface {
	HostActs(ctx context.Context) bool
	SubmitOnPullRequest(ctx context.Context, address, brief string) (goal.GoalView, error)
}

type pullWorkArgs struct {
	Address string `json:"address"`
	Brief   string `json:"brief"`
}

type pullWorkSwitch interface {
	MayWorkOnPullRequests(ctx context.Context) bool
}

func pullWorkTools(worker PullWorker) []Tool {
	if worker == nil {
		return nil
	}
	return []Tool{{
		Name: pullWorkName, InputSchema: jsontext.Value(pullWorkSchema), Description: pullWorkText,
		Call: func(ctx context.Context, raw jsontext.Value) (Result, error) {
			var args pullWorkArgs
			if err := decodeArgs(raw, &args); err != nil {
				return Result{Text: err.Error(), IsError: true}, nil
			}
			if !worker.HostActs(ctx) {
				return Result{Text: pullWorkRefusedText, IsError: true}, nil
			}
			view, err := worker.SubmitOnPullRequest(ctx, args.Address, args.Brief)
			if err != nil {
				return refusal(err)
			}
			return Result{Text: fmt.Sprintf("Started goal %s on %s: it is %s. The plan goes to the owner like any other goal, and the finished work is pushed to that pull request.", view.ID, view.PullRequest, view.State)}, nil
		},
	}}
}

func (b *Toolbox) WithPullWork(worker PullWorker) *Toolbox {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.puller = worker
	return b
}

func (b *Toolbox) pullWork(ctx context.Context, agent any) []Tool {
	if switched, ok := agent.(pullWorkSwitch); !ok || !switched.MayWorkOnPullRequests(ctx) {
		return nil
	}
	b.mu.Lock()
	worker, reviewer := b.puller, b.pullReviewer
	b.mu.Unlock()
	return slices.Concat(pullWorkTools(worker), pullReviewTools(reviewer))
}
