package ghwatch

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

const (
	closedWindow = 7 * 24 * time.Hour
	maxFailure   = 300
)

const query = `
fragment P on PullRequest {
  number title url state isDraft mergeable reviewDecision headRefOid isCrossRepository
  repository { nameWithOwner }
  author { login }
  comments(last: 1) { totalCount nodes { createdAt author { login } } }
  reviewThreads(last: 1) { totalCount nodes { comments(last: 1) { nodes { createdAt author { login } } } } }
  latestReviews(last: 5) { nodes { submittedAt state author { login } } }
  commits(last: 1) { nodes { commit { statusCheckRollup { state contexts(first: 100) { pageInfo { hasNextPage } nodes { ... on CheckRun { conclusion } ... on StatusContext { state } } } } } } }
}
query($authored: String!, $closed: String!, $asked: String!, $tagged: String!) {
  authored: search(query: $authored, type: ISSUE, first: 50) { nodes { ...P } }
  closed: search(query: $closed, type: ISSUE, first: 50) { nodes { ...P } }
  asked: search(query: $asked, type: ISSUE, first: 50) { nodes { ...P } }
  tagged: search(query: $tagged, type: ISSUE, first: 50) { nodes { ...P } }
}`

type Source struct {
	env []string
	now func() time.Time

	mu    sync.Mutex
	login string
}

var _ pullwatch.Source = (*Source)(nil)

func New(env []string, now func() time.Time) *Source {
	return &Source{env: slices.Clone(env), now: now}
}

func (s *Source) Observe(ctx context.Context) (pullwatch.Observation, error) {
	gh, err := s.lookPath()
	if err != nil {
		return pullwatch.Observation{}, errors.New("gh is not installed")
	}
	login, err := s.who(ctx, gh)
	if err != nil {
		return pullwatch.Observation{}, err
	}
	since := s.now().Add(-closedWindow).UTC().Format("2006-01-02")
	out, err := s.run(ctx, gh, "api", "graphql", "-f", "query="+query,
		"-f", "authored=is:pr is:open archived:false author:"+login,
		"-f", "closed=is:pr is:closed author:"+login+" closed:>="+since,
		"-f", "asked=is:pr is:open archived:false review-requested:"+login,
		"-f", "tagged=is:pr is:open archived:false mentions:"+login)
	if err != nil {
		return pullwatch.Observation{}, err
	}
	pulls, err := Parse(out)
	if err != nil {
		return pullwatch.Observation{}, err
	}
	return pullwatch.Observation{Login: login, Pulls: pulls}, nil
}

func (s *Source) who(ctx context.Context, gh string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.login != "" {
		return s.login, nil
	}
	out, err := s.run(ctx, gh, "api", "graphql", "-f", "query={viewer{login}}")
	if err != nil {
		return "", err
	}
	var answer struct {
		Data struct {
			Viewer struct {
				Login string `json:"login"`
			} `json:"viewer"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out, &answer); err != nil || answer.Data.Viewer.Login == "" {
		return "", errors.New("gh did not say who is logged in")
	}
	s.login = answer.Data.Viewer.Login
	return s.login, nil
}

func (s *Source) run(ctx context.Context, gh string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, gh, args...)
	cmd.Env = append(slices.Clone(s.env), "GH_PROMPT_DISABLED=1", "NO_COLOR=1", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(stderr.String())
		if text == "" {
			text = err.Error()
		}
		if len(text) > maxFailure {
			text = strings.ToValidUTF8(text[:maxFailure], "")
		}
		return nil, fmt.Errorf("gh: %s", text)
	}
	return stdout.Bytes(), nil
}

func (s *Source) lookPath() (string, error) {
	for _, entry := range s.env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			for _, dir := range filepath.SplitList(value) {
				candidate := filepath.Join(dir, "gh")
				if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
					return candidate, nil
				}
			}
			return "", exec.ErrNotFound
		}
	}
	return exec.LookPath("gh")
}
