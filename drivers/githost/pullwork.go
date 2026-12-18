package githost

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (h *Host) PullRequestHead(ctx context.Context, address string) (domain.PullHead, error) {
	ref, err := domain.ParsePullAddress(address)
	if err != nil {
		return domain.PullHead{}, err
	}
	gh, err := h.lookPath("gh")
	if err != nil {
		return domain.PullHead{}, errors.New("githost: gh is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	out, err := h.command(ctx, "", gh, "", "pr", "view", address, "--json", "state,isDraft,author,headRefName,headRefOid,isCrossRepository,number,url")
	if err != nil {
		return domain.PullHead{}, err
	}
	var view struct {
		State  string `json:"state"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
		HeadBranch string `json:"headRefName"`
		HeadCommit string `json:"headRefOid"`
		Cross      bool   `json:"isCrossRepository"`
		Number     int    `json:"number"`
		URL        string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out.stdout), &view); err != nil {
		return domain.PullHead{}, fmt.Errorf("githost: gh did not answer with the head of %s: %w", address, err)
	}
	commit, err := domain.ParseGitHash(view.HeadCommit)
	if err != nil {
		return domain.PullHead{}, fmt.Errorf("githost: gh did not name the head commit of %s: %w", address, err)
	}
	if view.Number != ref.Number || view.HeadBranch == "" || view.Author.Login == "" {
		return domain.PullHead{}, fmt.Errorf("githost: gh answered about another pull request than %s", address)
	}
	viewer, err := h.command(ctx, "", gh, "", "api", "user", "--jq", ".login")
	if err != nil {
		return domain.PullHead{}, err
	}
	return domain.PullHead{
		Address: address, Repo: ref.Repo, Number: ref.Number, Author: view.Author.Login, HeadBranch: view.HeadBranch, HeadCommit: commit,
		Open: view.State == "OPEN", SameRepo: !view.Cross, ByViewer: strings.EqualFold(view.Author.Login, viewer.stdout),
	}, nil
}

func (h *Host) FetchCommit(ctx context.Context, repository domain.Repository, branch domain.Branch, commit domain.GitHash) error {
	repo := repository.String()
	if h.hasCommit(ctx, repo, commit) {
		return nil
	}
	if _, err := h.gitIn(ctx, repo, "fetch", "--no-tags", "--quiet", originRemote, "refs/heads/"+branch.String()); err != nil {
		return err
	}
	if !h.hasCommit(ctx, repo, commit) {
		return fmt.Errorf("githost: the branch %s of origin no longer holds the commit %s of the pull request, so it moved after it was read", branch, commit)
	}
	return nil
}

func (h *Host) hasCommit(ctx context.Context, repo string, commit domain.GitHash) bool {
	_, err := h.gitIn(ctx, repo, "cat-file", "-e", commit.String()+"^{commit}")
	return err == nil
}
