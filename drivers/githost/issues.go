package githost

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (h *Host) OpenIssues(ctx context.Context, repo string) ([]domain.Issue, error) {
	binary, err := h.lookPath("gh")
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("gh is not installed, so no issue can be read. Install it and try again.")
	}
	if err != nil {
		return nil, unread(repo)
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	out, err := h.command(ctx, "", binary, "", "issue", "list", "--repo", "github.com/"+repo, "--state", "open", "--search", "sort:updated-desc", "--limit", strconv.Itoa(domain.MaxListedIssues), "--json", "number,title,body,labels,author,updatedAt")
	if err != nil {
		return nil, issueFailure(ctx, repo, err)
	}
	var listed []struct {
		Number    int       `json:"number"`
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		Author    login     `json:"author"`
		UpdatedAt time.Time `json:"updatedAt"`
		Labels    []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal([]byte(out.stdout), &listed); err != nil {
		return nil, unread(repo)
	}
	issues := make([]domain.Issue, 0, len(listed))
	for _, l := range listed {
		var labels []string
		for _, label := range l.Labels {
			labels = append(labels, label.Name)
		}
		issues = append(issues, domain.NewIssue(domain.IssueRef{Repo: repo, Number: l.Number}, l.Title, l.Body, l.Author.Login, labels, l.UpdatedAt))
	}
	return issues, nil
}

var serverError = regexp.MustCompile(`http 5\d\d`)

func issueFailure(ctx context.Context, repo string, err error) error {
	said := strings.ToLower(err.Error())
	mentions := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(said, part) {
				return true
			}
		}
		return false
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("GitHub did not answer in time for %s. Try again.", repo)
	case mentions("gh auth login", "http 401"):
		return errors.New("gh is not signed in to GitHub. Run gh auth login and try again.")
	case mentions("rate limit"):
		return errors.New("GitHub is limiting requests right now. Try again in a few minutes.")
	case serverError.MatchString(said):
		return errors.New("GitHub is having trouble right now. Try again in a few minutes.")
	case mentions("tls handshake timeout"):
		return errors.New("GitHub took too long to answer. Try again.")
	case mentions("disabled issues"):
		return fmt.Errorf("Issues are turned off on %s.", repo)
	case mentions("error connecting to", "could not resolve host", "no such host", "dial tcp", "network is unreachable"):
		return errors.New("GitHub cannot be reached. Check the network and try again.")
	}
	return unread(repo)
}

func unread(repo string) error {
	return fmt.Errorf("The issues of %s could not be read. Check that gh can see the repository.", repo)
}
