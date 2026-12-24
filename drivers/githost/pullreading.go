package githost

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	maxDiffBytes = 120 << 10
	diffCutNote  = "\n[diff cut at 120 KB]"
	maxOpinion   = 1000
)

var jobLink = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/actions/runs/[0-9]+/job/([0-9]+)(?:[?#].*)?$`)

var reviewFlags = map[domain.PullReviewVerdict]string{
	domain.PullReviewComment:        "--comment",
	domain.PullReviewApprove:        "--approve",
	domain.PullReviewRequestChanges: "--request-changes",
}

type login struct {
	Login string `json:"login"`
}

type pullCheck struct {
	Name       string `json:"name"`
	Context    string `json:"context"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	State      string `json:"state"`
	Link       string `json:"detailsUrl"`
}

type pullOpinion struct {
	Author login  `json:"author"`
	State  string `json:"state"`
	Body   string `json:"body"`
}

func (h *Host) ReadPullRequest(ctx context.Context, address string) (domain.PullReading, error) {
	ref, err := domain.ParsePullAddress(address)
	if err != nil {
		return domain.PullReading{}, err
	}
	viewed, err := h.gh(ctx, actTimeout, "pr", "view", address, "--json", "title,body,author,state,isDraft,baseRefName,headRefName,reviewDecision,statusCheckRollup,latestReviews")
	if err != nil {
		return domain.PullReading{}, err
	}
	reading, err := readingOf(address, viewed.stdout)
	if err != nil {
		return domain.PullReading{}, err
	}
	h.readCheckLogs(ctx, ref, reading.Checks)
	diff, err := h.gh(ctx, actTimeout, "pr", "diff", address)
	if err != nil {
		return domain.PullReading{}, err
	}
	reading.Diff = cutDiff(diff.stdout)
	return reading, nil
}

func (h *Host) FailedChecks(ctx context.Context, address string) ([]domain.PullCheck, error) {
	ref, err := domain.ParsePullAddress(address)
	if err != nil {
		return nil, err
	}
	viewed, err := h.gh(ctx, askTimeout, "pr", "view", address, "--json", "state,statusCheckRollup")
	if err != nil {
		return nil, err
	}
	reading, err := readingOf(address, viewed.stdout)
	if err != nil {
		return nil, err
	}
	failed := slices.DeleteFunc(reading.Checks, func(c domain.PullCheck) bool { return !c.Failed() })
	h.readCheckLogs(ctx, ref, failed)
	return failed, nil
}

func (h *Host) readCheckLogs(ctx context.Context, ref domain.PullRef, checks []domain.PullCheck) {
	read := 0
	for i, c := range checks {
		job := jobLink.FindStringSubmatch(c.Link)
		if read == domain.MaxCheckLogs || !c.Failed() || job == nil || !strings.EqualFold(job[1], ref.Repo) {
			continue
		}
		read++
		out, err := h.gh(ctx, askTimeout, "run", "view", "--job", job[2], "--repo", ref.Repo, "--log-failed")
		if err == nil {
			checks[i].Log = domain.CleanCheckLog(out.stdout)
		}
	}
}

func readingOf(address, raw string) (domain.PullReading, error) {
	var view struct {
		Title      string        `json:"title"`
		Body       string        `json:"body"`
		State      string        `json:"state"`
		IsDraft    bool          `json:"isDraft"`
		BaseBranch string        `json:"baseRefName"`
		HeadBranch string        `json:"headRefName"`
		Decision   string        `json:"reviewDecision"`
		Author     login         `json:"author"`
		Checks     []pullCheck   `json:"statusCheckRollup"`
		Reviews    []pullOpinion `json:"latestReviews"`
	}
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		return domain.PullReading{}, fmt.Errorf("githost: gh did not answer with %s: %w", address, err)
	}
	state := domain.PullState(strings.ToLower(view.State))
	if !slices.Contains([]domain.PullState{domain.PullOpen, domain.PullMerged, domain.PullClosed}, state) {
		return domain.PullReading{}, fmt.Errorf("githost: gh answered with the state %q of %s", view.State, address)
	}
	reading := domain.PullReading{
		Address: address, Title: view.Title, Body: view.Body, Author: view.Author.Login, State: state, Draft: view.IsDraft,
		Base: view.BaseBranch, Head: view.HeadBranch, Decision: decisionOf(view.Decision),
	}
	for _, c := range view.Checks {
		reading.Checks = append(reading.Checks, domain.PullCheck{Name: firstSet(c.Name, c.Context), Result: strings.ToLower(firstSet(c.Conclusion, c.State, c.Status)), Link: c.Link})
	}
	for _, r := range view.Reviews {
		reading.Opinions = append(reading.Opinions, domain.PullOpinion{Author: r.Author.Login, State: r.State, Body: clipRunes(strings.TrimSpace(r.Body), maxOpinion)})
	}
	return reading, nil
}

func decisionOf(raw string) domain.PullDecision {
	switch raw {
	case "APPROVED":
		return domain.DecisionApproved
	case "CHANGES_REQUESTED":
		return domain.DecisionChangesRequested
	}
	return domain.DecisionNone
}

func firstSet(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func clipRunes(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most {
		return text
	}
	return string(runes[:most]) + "..."
}

func cutDiff(diff string) string {
	if len(diff) <= maxDiffBytes {
		return diff
	}
	kept := diff[:maxDiffBytes]
	if i := strings.LastIndexByte(kept, '\n'); i >= 0 {
		kept = kept[:i]
	}
	return strings.ToValidUTF8(kept, "") + diffCutNote
}

func (h *Host) ReviewPullRequest(ctx context.Context, address string, verdict domain.PullReviewVerdict, body string) error {
	if _, err := domain.ParsePullAddress(address); err != nil {
		return err
	}
	flag, ok := reviewFlags[verdict]
	if !ok {
		_, err := domain.ParsePullReviewVerdict(string(verdict))
		return err
	}
	text, err := domain.ParsePullReviewBody(verdict, body)
	if err != nil {
		return err
	}
	args := []string{"pr", "review", address, flag}
	if text != "" {
		args = append(args, "--body-file", "-")
	}
	_, err = h.ghInput(ctx, actTimeout, text, args...)
	return err
}
