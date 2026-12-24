package githost

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"
)

const actTimeout = 60 * time.Second

var mergeMethods = []string{"--squash", "--merge", "--rebase"}

func (h *Host) gh(ctx context.Context, timeout time.Duration, args ...string) (result, error) {
	return h.ghInput(ctx, timeout, "", args...)
}

func (h *Host) ghKeeping(ctx context.Context, timeout time.Duration, keep int, stdin string, args ...string) (result, error) {
	binary, err := h.lookPath("gh")
	if err != nil {
		return result{}, errors.New("githost: gh is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return h.run(ctx, keep, "", binary, stdin, args...)
}

func (h *Host) ghInput(ctx context.Context, timeout time.Duration, stdin string, args ...string) (result, error) {
	return h.ghKeeping(ctx, timeout, 0, stdin, args...)
}

func (h *Host) PullRequestPhase(ctx context.Context, address string) (string, error) {
	out, err := h.gh(ctx, askTimeout, "pr", "view", address, "--json", "state,isDraft")
	if err != nil {
		return "", err
	}
	var view struct {
		State   string `json:"state"`
		IsDraft bool   `json:"isDraft"`
	}
	if err := json.Unmarshal([]byte(out.stdout), &view); err != nil {
		return "", fmt.Errorf("githost: gh did not answer with the state of %s: %w", address, err)
	}
	switch {
	case view.State == "MERGED":
		return "merged", nil
	case view.State == "CLOSED":
		return "closed", nil
	case view.State == "OPEN" && view.IsDraft:
		return "draft", nil
	case view.State == "OPEN":
		return "open", nil
	}
	return "", fmt.Errorf("githost: gh answered with the state %q of %s", view.State, address)
}

func (h *Host) MarkPullRequestReady(ctx context.Context, address string) error {
	_, err := h.gh(ctx, actTimeout, "pr", "ready", address)
	return err
}

func (h *Host) MergePullRequest(ctx context.Context, address string) error {
	var err error
	for _, method := range mergeMethods {
		if _, err = h.gh(ctx, actTimeout, "pr", "merge", address, method); err == nil || !strings.Contains(err.Error(), "not allowed") {
			return err
		}
	}
	return err
}
