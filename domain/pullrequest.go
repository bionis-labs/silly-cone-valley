package domain

import "slices"

type PullRequest struct {
	merged bool
	head   GitHash
}

func ParsePullRequest(state, head string) (PullRequest, error) {
	if !slices.Contains([]string{"OPEN", "CLOSED", "MERGED"}, state) {
		return PullRequest{}, invalid("state", "is not OPEN, CLOSED or MERGED")
	}
	commit, err := ParseGitHash(head)
	if err != nil {
		return PullRequest{}, err
	}
	return PullRequest{merged: state == "MERGED", head: commit}, nil
}

func (p PullRequest) Merged() bool { return p.merged }

func (p PullRequest) Head() GitHash { return p.head }

func (g Goal) ShippedPullRequest(root RootID) (string, bool) {
	address := LandingIn(g.landings, root).PullRequest()
	return address, g.state == GoalStateShipped && address != ""
}
