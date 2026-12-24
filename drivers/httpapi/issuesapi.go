package httpapi

import (
	"net/http"
	"time"
)

type issueRootDTO struct {
	Root string `json:"root"`
	Repo string `json:"repo"`
}

type issueDTO struct {
	issueRefDTO
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Labels    []string  `json:"labels"`
	Author    string    `json:"author"`
	UpdatedAt time.Time `json:"updated_at"`
	GoalID    string    `json:"goal_id"`
}

type issuesResponse struct {
	Repos   []issueRootDTO `json:"repos"`
	Issues  []issueDTO     `json:"issues"`
	Failure string         `json:"failure"`
	More    bool           `json:"more"`
}

func (s *Server) issuesSnapshot(w http.ResponseWriter, r *http.Request) {
	read := s.opts.Goal.Issues
	if r.URL.Query().Get("repos") == "only" {
		read = s.opts.Goal.IssueRepos
	}
	list, err := read(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := issuesResponse{Repos: []issueRootDTO{}, Issues: []issueDTO{}, Failure: list.Failure, More: list.More}
	for _, repo := range list.Repos {
		out.Repos = append(out.Repos, issueRootDTO(repo))
	}
	for _, i := range list.Issues {
		out.Issues = append(out.Issues, issueDTO{
			issueRefDTO: issueRefDTO{Address: i.Ref.Address(), Repo: i.Ref.Repo, Number: i.Ref.Number},
			Title:       i.Title, Body: i.Body, Labels: i.Labels, Author: i.Author, UpdatedAt: i.UpdatedAt, GoalID: i.Goal,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
