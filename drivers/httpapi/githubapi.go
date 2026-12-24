package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

type githubSetPayload struct {
	Watch       *bool   `json:"watch"`
	HostActs    *bool   `json:"host_acts"`
	PersonasAct *bool   `json:"personas_act"`
	Delivery    *string `json:"delivery"`
}

type githubSettingsDTO struct {
	Watch       bool   `json:"watch"`
	HostActs    bool   `json:"host_acts"`
	PersonasAct bool   `json:"personas_act"`
	Delivery    string `json:"delivery"`
}

type githubEventDTO struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	Line    string    `json:"line"`
	Address string    `json:"address"`
	Told    bool      `json:"told"`
}

type githubDTO struct {
	githubSettingsDTO
	Login     string           `json:"login"`
	CheckedAt *time.Time       `json:"checked_at"`
	Failure   string           `json:"failure"`
	Open      int              `json:"open"`
	Events    []githubEventDTO `json:"events"`
	Red       []githubRedDTO   `json:"red"`
}

type githubRedDTO struct {
	Address string `json:"address"`
	Repo    string `json:"repo"`
	Number  int    `json:"number"`
	Title   string `json:"title"`
	Tries   int    `json:"tries"`
	Reason  string `json:"reason"`
}

type fixPullPayload struct {
	Address string `json:"address"`
}

var githubCommands = map[string]commandSpec{
	"github.set": spec(`{"watch": "true to watch GitHub for the owner's pull requests (the key is needed)", "host_acts": "true to let the host act on what the watch sees (the key is needed)", "personas_act": "true to let personas act on pull requests without asking (the key is needed)", "delivery": "how far finished work is delivered by itself: local, pushed, draft_pr or open_pr (the key is needed)"}`, bound((*Server).setGithub)),
	"pull.fix":   spec(`{"address": "https://github.com/owner/repository/pull/12"}`, bound((*Server).fixPull)),
}

func (s *Server) setGithub(ctx context.Context, p githubSetPayload) (any, error) {
	for field, value := range map[string]*bool{"watch": p.Watch, "host_acts": p.HostActs, "personas_act": p.PersonasAct} {
		if value == nil {
			return nil, &domain.ValidationError{Field: field, Reason: "Send true or false."}
		}
	}
	if p.Delivery == nil {
		return nil, &domain.ValidationError{Field: "delivery", Reason: "Send local, pushed, draft_pr or open_pr."}
	}
	settings, err := s.opts.PullWatch.Configure(ctx, pullwatch.Settings{Watch: *p.Watch, HostActs: *p.HostActs, PersonasAct: *p.PersonasAct, Delivery: domain.DeliveryStage(*p.Delivery)})
	if err != nil {
		return nil, err
	}
	return toGithubSettingsDTO(settings), nil
}

func (s *Server) fixPull(ctx context.Context, p fixPullPayload) (any, error) {
	var view goal.GoalView
	if err := s.opts.PullWatch.OwnerFix(ctx, p.Address, func(ctx context.Context) (err error) {
		view, err = s.opts.Goal.FixPullRequest(ctx, p.Address)
		return err
	}); err != nil {
		return nil, err
	}
	return toGoalDTO(view), nil
}

func toGithubSettingsDTO(s pullwatch.Settings) githubSettingsDTO {
	return githubSettingsDTO{Watch: s.Watch, HostActs: s.HostActs, PersonasAct: s.PersonasAct, Delivery: string(s.Delivery)}
}

func (s *Server) githubSnapshot(w http.ResponseWriter, r *http.Request) {
	status, err := s.opts.PullWatch.Status(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := githubDTO{githubSettingsDTO: toGithubSettingsDTO(status.Settings), Login: status.Login, Failure: status.Failure, Open: status.Open, Events: make([]githubEventDTO, 0, len(status.Events)), Red: make([]githubRedDTO, 0, len(status.Red))}
	if !status.CheckedAt.IsZero() {
		out.CheckedAt = &status.CheckedAt
	}
	for _, e := range status.Events {
		out.Events = append(out.Events, githubEventDTO{At: e.At, Kind: string(e.Kind), Line: e.Line, Address: e.Address, Told: e.Told})
	}
	for _, p := range status.Red {
		out.Red = append(out.Red, githubRedDTO{Address: p.Address, Repo: p.Ref.Repo, Number: p.Ref.Number, Title: p.Title, Tries: p.Tries, Reason: p.Reason})
	}
	writeJSON(w, http.StatusOK, out)
}
