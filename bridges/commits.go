package bridges

import (
	"context"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const minCommitPrefix = 7

type projectReader interface {
	GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error)
}

type commitReader struct {
	tasks    *task.Service
	projects projectReader
	git      *gitrepo.Git
	newID    func() string
}

func (c commitReader) Read(ctx context.Context, commit, path string) (string, error) {
	prefix := strings.ToLower(strings.TrimSpace(commit))
	if len(prefix) < minCommitPrefix || !isHex(prefix) {
		return "", fmt.Errorf("%w: give at least %d hex characters of a commit hash from the work log", domain.ErrInvalid, minCommitPrefix)
	}
	project, kind, found, err := c.find(ctx, prefix)
	if err != nil {
		return "", err
	}
	owner, err := c.projects.GetProject(ctx, project)
	if err != nil {
		return "", err
	}
	root, ok := owner.Root(found.Root)
	switch {
	case found.Root == "":
		root = owner.Home()
	case !ok:
		return "", fmt.Errorf("%w: commit %s is in the root %s, which is no longer part of the project", domain.ErrNotFound, prefix, found.Root)
	}
	hash, err := domain.ParseGitHash(found.Commit)
	if err != nil {
		return "", err
	}
	text, truncated, err := c.git.Show(ctx, root.Repository().String(), hash, strings.TrimPrefix(path, "/"))
	if err != nil {
		return "", err
	}
	if kind == domain.KindResearch {
		marker, err := domain.FreshMarker(text, c.newID)
		if err != nil {
			return "", err
		}
		text = domain.FrameResearchCommit(hash, marker, text)
	}
	if truncated {
		text += "\n[cut: the output was longer than the limit]"
	}
	return text, nil
}

func (c commitReader) find(ctx context.Context, prefix string) (domain.ProjectID, domain.TaskKind, domain.AttemptCommit, error) {
	board, err := c.tasks.Board(ctx)
	if err != nil {
		return "", "", domain.AttemptCommit{}, err
	}
	for _, t := range board.Tasks {
		attempts, err := c.tasks.Attempts(ctx, t.ID)
		if err != nil {
			return "", "", domain.AttemptCommit{}, err
		}
		for _, a := range attempts {
			for _, commit := range a.Commits() {
				if strings.HasPrefix(commit.Commit, prefix) {
					return domain.ProjectID(t.ProjectID), domain.TaskKind(t.Kind), commit, nil
				}
			}
		}
	}
	return "", "", domain.AttemptCommit{}, fmt.Errorf("%w: commit %s", domain.ErrNotFound, prefix)
}

func isHex(s string) bool {
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
