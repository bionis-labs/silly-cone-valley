package ghwatch

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type login struct {
	Login string `json:"login"`
}

type voice struct {
	CreatedAt time.Time `json:"createdAt"`
	Author    *login    `json:"author"`
}

type rollup struct {
	State    string `json:"state"`
	Contexts struct {
		PageInfo struct {
			HasNextPage bool `json:"hasNextPage"`
		} `json:"pageInfo"`
		Nodes []struct {
			Conclusion string `json:"conclusion"`
			State      string `json:"state"`
		} `json:"nodes"`
	} `json:"contexts"`
}

func (r rollup) onlyUnfinished() bool {
	if r.Contexts.PageInfo.HasNextPage {
		return false
	}
	checks := make([]domain.PullCheck, len(r.Contexts.Nodes))
	for i, c := range r.Contexts.Nodes {
		checks[i].Result = strings.ToLower(cmp.Or(c.Conclusion, c.State))
	}
	return !domain.AnyFailed(checks) && len(domain.RedOnly(checks)) > 0
}

type node struct {
	Number         int    `json:"number"`
	Title          string `json:"title"`
	URL            string `json:"url"`
	State          string `json:"state"`
	IsDraft        bool   `json:"isDraft"`
	Mergeable      string `json:"mergeable"`
	ReviewDecision string `json:"reviewDecision"`
	HeadCommit     string `json:"headRefOid"`
	Cross          bool   `json:"isCrossRepository"`
	Repository     struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
	Author   *login `json:"author"`
	Comments struct {
		TotalCount int     `json:"totalCount"`
		Nodes      []voice `json:"nodes"`
	} `json:"comments"`
	ReviewThreads struct {
		TotalCount int `json:"totalCount"`
		Nodes      []struct {
			Comments struct {
				Nodes []voice `json:"nodes"`
			} `json:"comments"`
		} `json:"nodes"`
	} `json:"reviewThreads"`
	LatestReviews struct {
		Nodes []struct {
			SubmittedAt time.Time `json:"submittedAt"`
			Author      *login    `json:"author"`
		} `json:"nodes"`
	} `json:"latestReviews"`
	Commits struct {
		Nodes []struct {
			Commit struct {
				StatusCheckRollup *rollup `json:"statusCheckRollup"`
			} `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
}

type search struct {
	Nodes []node `json:"nodes"`
}

type reply struct {
	Data struct {
		Authored search `json:"authored"`
		Closed   search `json:"closed"`
		Asked    search `json:"asked"`
		Tagged   search `json:"tagged"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func Parse(raw []byte) ([]domain.PullSight, error) {
	var r reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("ghwatch: GitHub did not answer with pull requests: %w", err)
	}
	if len(r.Errors) > 0 {
		return nil, fmt.Errorf("ghwatch: GitHub refused the search: %s", r.Errors[0].Message)
	}
	sights := map[domain.PullRef]domain.PullSight{}
	var order []domain.PullRef
	take := func(from search, mark func(*domain.PullSight)) {
		for _, n := range from.Nodes {
			if n.Number == 0 || n.Repository.NameWithOwner == "" {
				continue
			}
			sight := sightOf(n)
			if known, ok := sights[sight.Ref]; ok {
				sight = known
			} else {
				order = append(order, sight.Ref)
			}
			mark(&sight)
			sights[sight.Ref] = sight
		}
	}
	none := func(*domain.PullSight) {}
	take(r.Data.Authored, none)
	take(r.Data.Closed, none)
	take(r.Data.Asked, func(s *domain.PullSight) { s.ReviewRequested = true })
	take(r.Data.Tagged, func(s *domain.PullSight) { s.Mentioned = true })
	out := make([]domain.PullSight, 0, len(order))
	for _, ref := range order {
		out = append(out, sights[ref])
	}
	return out, nil
}

func sightOf(n node) domain.PullSight {
	sight := domain.PullSight{
		Ref: domain.PullRef{Repo: n.Repository.NameWithOwner, Number: n.Number}, Title: n.Title, Address: n.URL, Author: nameOf(n.Author),
		State: stateOf(n.State), Draft: n.IsDraft, Checks: checksOf(n), Conflicts: n.Mergeable == "CONFLICTING",
		Talk: n.Comments.TotalCount + n.ReviewThreads.TotalCount, Head: n.HeadCommit, Fork: n.Cross,
	}
	switch n.ReviewDecision {
	case "APPROVED":
		sight.Decision = domain.DecisionApproved
	case "CHANGES_REQUESTED":
		sight.Decision = domain.DecisionChangesRequested
	}
	var latest time.Time
	hear := func(at time.Time, who *login) {
		if who != nil && at.After(latest) {
			latest, sight.LastVoice = at, who.Login
		}
	}
	for _, c := range n.Comments.Nodes {
		hear(c.CreatedAt, c.Author)
	}
	for _, t := range n.ReviewThreads.Nodes {
		for _, c := range t.Comments.Nodes {
			hear(c.CreatedAt, c.Author)
		}
	}
	for _, r := range n.LatestReviews.Nodes {
		hear(r.SubmittedAt, r.Author)
	}
	return sight
}

func nameOf(l *login) string {
	if l == nil {
		return ""
	}
	return l.Login
}

func stateOf(state string) domain.PullState {
	switch state {
	case "MERGED":
		return domain.PullMerged
	case "CLOSED":
		return domain.PullClosed
	}
	return domain.PullOpen
}

func checksOf(n node) domain.PullChecks {
	if len(n.Commits.Nodes) == 0 || n.Commits.Nodes[0].Commit.StatusCheckRollup == nil {
		return domain.ChecksNone
	}
	switch n.Commits.Nodes[0].Commit.StatusCheckRollup.State {
	case "SUCCESS":
		return domain.ChecksPassing
	case "FAILURE", "ERROR":
		if n.Commits.Nodes[0].Commit.StatusCheckRollup.onlyUnfinished() {
			return domain.ChecksUnfinished
		}
		return domain.ChecksFailing
	}
	return domain.ChecksPending
}
