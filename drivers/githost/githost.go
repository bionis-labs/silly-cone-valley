package githost

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxBodyBytes = 60 << 10
	originRemote = "origin"
	askTimeout   = 30 * time.Second
)

type Host struct {
	git   string
	hooks string
	env   []string
}

func New(scratch string, env []string) (*Host, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("githost: git is not installed: %w", err)
	}
	hooks := filepath.Join(scratch, "empty-hooks")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		return nil, fmt.Errorf("githost: create scratch folder: %w", err)
	}
	return &Host{git: git, hooks: hooks, env: slices.Clone(env)}, nil
}

func (h *Host) lookPath(name string) (string, error) {
	path := ""
	found := false
	for _, entry := range h.env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			path, found = value, true
		}
	}
	if !found {
		return exec.LookPath(name)
	}
	for _, dir := range filepath.SplitList(path) {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", exec.ErrNotFound
}

type tail struct {
	most int
	kept []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if t.most > 0 && len(t.kept) > 2*t.most {
		t.kept = append(t.kept[:0], t.last()...)
	}
	return len(p), nil
}

func (t *tail) last() []byte {
	if t.most == 0 {
		return t.kept
	}
	return t.kept[max(0, len(t.kept)-t.most):]
}

type result struct {
	stdout string
	stderr string
}

func (h *Host) command(ctx context.Context, dir, binary, stdin string, args ...string) (result, error) {
	return h.run(ctx, 0, dir, binary, stdin, args...)
}

func (h *Host) run(ctx context.Context, keep int, dir, binary, stdin string, args ...string) (result, error) {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(h.env), "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1", "NO_COLOR=1", "LC_ALL=C")
	stdout := tail{most: keep}
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	err := cmd.Run()
	out := result{stdout: strings.TrimSpace(string(stdout.last())), stderr: strings.TrimSpace(stderr.String())}
	if err != nil {
		return out, commandError{text: redacted(fmt.Sprintf("%s %s: %v: %s", path.Base(binary), strings.Join(withoutCredentials(args), " "), err, out.stderr)), err: err}
	}
	return out, nil
}

var secretForms = regexp.MustCompile(`(?i)gh[pousr]_[a-z0-9]{20,}|github_pat_[a-z0-9_]{20,}|(?:proxy-)?authorization\s*[:=]\s*(?:(?:token|bearer|basic)\s+)?\S+|x-access-token\s*[:=]\s*\S+|\b[0-9a-f]{40}\b|(://)\S*@`)

func redacted(text string) string {
	return secretForms.ReplaceAllStringFunc(text, func(found string) string {
		if strings.HasPrefix(found, "://") {
			return "://"
		}
		return "[removed]"
	})
}

type commandError struct {
	text string
	err  error
}

func (e commandError) Error() string { return e.text }

func (e commandError) Unwrap() error { return e.err }

func withoutCredentials(args []string) []string {
	shown := slices.Clone(args)
	for i, arg := range shown {
		if u, err := url.Parse(arg); err == nil && u.User != nil {
			u.User = nil
			shown[i] = u.String()
		}
	}
	return shown
}

func (h *Host) gitIn(ctx context.Context, repo string, args ...string) (result, error) {
	guarded := append([]string{"-c", "core.hooksPath=" + h.hooks, "-c", "core.fsmonitor=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)
	return h.command(ctx, repo, h.git, "", guarded...)
}

func (h *Host) Land(ctx context.Context, req task.LandRequest) (task.LandResult, error) {
	repo, branch := req.Repository.String(), cmp.Or(req.Branch, req.Task.Branch())
	remote, err := h.gitIn(ctx, repo, "config", "--get", "remote."+originRemote+".url")
	if err != nil {
		return task.LandResult{}, errors.Join(task.ErrNoRemote, err)
	}
	if req.Commit == (domain.GitHash{}) {
		return task.LandResult{}, errors.New("githost: there is no recorded commit to push")
	}
	if _, err := h.gitIn(ctx, repo, "cat-file", "-e", req.Commit.String()+"^{commit}"); err != nil {
		return task.LandResult{}, fmt.Errorf("githost: the recorded commit %s is not in the repository, nothing was pushed: %w", req.Commit, err)
	}
	if _, err := h.gitIn(ctx, repo, "push", "--no-verify", originRemote, req.Commit.String()+":refs/heads/"+branch.String()); err != nil {
		if req.PullRequest != "" {
			return task.LandResult{}, fmt.Errorf("githost: the branch %s of the pull request did not take the push, so it may have moved since the work started, and nothing was forced: %w", branch, err)
		}
		return task.LandResult{}, err
	}
	compare := compareURL(remote.stdout, req.Base, branch)
	pullRequest, note := req.PullRequest, ""
	if req.Stage.HasPullRequest() {
		pullRequest, note = h.reachPullRequest(ctx, req, branch, repo)
	}
	landing, err := domain.ParseLanding(branch, true, pullRequest, compare)
	if err != nil {
		return task.LandResult{}, err
	}
	return task.LandResult{Landing: landing, Note: note}, nil
}

func (h *Host) reachPullRequest(ctx context.Context, req task.LandRequest, branch domain.Branch, repo string) (pullRequest, note string) {
	pullRequest, note = req.PullRequest, ""
	if pullRequest == "" {
		pullRequest, note = h.openPullRequest(ctx, req, branch, repo)
	}
	if pullRequest == "" || req.Stage != domain.StageOpenPR {
		return pullRequest, note
	}
	if phase, err := h.PullRequestPhase(ctx, pullRequest); err == nil && phase == string(domain.PullPhaseDraft) {
		if err := h.MarkPullRequestReady(ctx, pullRequest); err != nil {
			return pullRequest, "The pull request is still a draft: it could not be marked ready.\n\n" + err.Error()
		}
	}
	return pullRequest, note
}

func (h *Host) openPullRequest(ctx context.Context, req task.LandRequest, branch domain.Branch, repo string) (pullRequest, note string) {
	gh, err := h.lookPath("gh")
	if err != nil {
		return "", "The branch is pushed. gh is not installed, so no pull request was opened."
	}
	scope := repoArgs(h.remoteURL(ctx, req.Repository.String()))
	list := append([]string{"pr", "list", "--head", branch.String(), "--state", "open", "--json", "url", "--jq", ".[0].url // empty"}, scope...)
	if existing, err := h.command(ctx, repo, gh, "", list...); err == nil && strings.HasPrefix(existing.stdout, "https://") {
		return existing.stdout, ""
	}
	body := req.Body
	if len(body) > maxBodyBytes {
		body = strings.ToValidUTF8(body[:maxBodyBytes], "")
	}
	create, kind := []string{"pr", "create"}, "pull request"
	if req.Stage == domain.StageDraftPR {
		create, kind = append(create, "--draft"), "draft pull request"
	}
	create = append(create, "--head", branch.String(), "--base", req.Base.String(), "--title", req.Title, "--body-file", "-")
	created, err := h.command(ctx, repo, gh, body, append(create, scope...)...)
	if err != nil {
		return "", "The branch is pushed. The " + kind + " could not be opened.\n\n" + err.Error()
	}
	lines := strings.Split(created.stdout, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "https://") {
			return strings.TrimSpace(lines[i]), ""
		}
	}
	return "", "The branch is pushed. gh did not print a pull request address."
}

func (h *Host) PullRequest(ctx context.Context, address string) (domain.PullRequest, error) {
	gh, err := h.lookPath("gh")
	if err != nil {
		return domain.PullRequest{}, errors.New("githost: gh is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	out, err := h.command(ctx, "", gh, "", "pr", "view", address, "--json", "state,headRefOid")
	if err != nil {
		return domain.PullRequest{}, err
	}
	var view struct {
		State string `json:"state"`
		Head  string `json:"headRefOid"`
	}
	if err := json.Unmarshal([]byte(out.stdout), &view); err != nil {
		return domain.PullRequest{}, fmt.Errorf("githost: gh did not answer with the state of %s: %w", address, err)
	}
	return domain.ParsePullRequest(view.State, view.Head)
}

func (h *Host) remoteURL(ctx context.Context, repo string) string {
	out, err := h.gitIn(ctx, repo, "config", "--get", "remote."+originRemote+".url")
	if err != nil {
		return ""
	}
	return out.stdout
}

func repoArgs(remote string) []string {
	if repo, ok := domain.GitHubRepo(remote); ok {
		return []string{"--repo", repo}
	}
	return nil
}

func compareURL(remote string, base, branch domain.Branch) string {
	repo, ok := domain.GitHubRepo(remote)
	if !ok {
		return ""
	}
	u := url.URL{Scheme: "https", Host: "github.com", Path: "/" + repo + "/compare/" + base.String() + "..." + branch.String()}
	return u.String()
}
