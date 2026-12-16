package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func (g *Git) ResolveFolder(_ context.Context, folder domain.Repository) (domain.Repository, error) {
	path, err := filepath.EvalSymlinks(folder.String())
	if err != nil {
		return folder, fmt.Errorf("gitrepo: %w: %s", task.ErrNoFolder, folder)
	}
	resolved, err := domain.ParseRepository(path)
	if err != nil {
		return folder, fmt.Errorf("gitrepo: %w: %s", task.ErrNoFolder, folder)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return folder, fmt.Errorf("gitrepo: %w: %s", task.ErrNoFolder, folder)
	}
	if _, err := os.Lstat(filepath.Join(path, ".git")); err == nil {
		return folder, fmt.Errorf("gitrepo: %w: %s", task.ErrRepositoryTop, folder)
	}
	return resolved, nil
}

func (g *Git) BaseCommit(ctx context.Context, repository domain.Repository, branch domain.Branch) (domain.GitHash, error) {
	if info, err := os.Stat(repository.String()); err != nil || !info.IsDir() {
		return domain.GitHash{}, fmt.Errorf("gitrepo: %w: %s", task.ErrNoFolder, repository)
	}
	if _, _, err := g.run(ctx, invocation{dir: repository.String()}, "rev-parse", "--git-dir"); err != nil {
		if ctx.Err() != nil {
			return domain.GitHash{}, err
		}
		return domain.GitHash{}, fmt.Errorf("gitrepo: %w: %s: %w", task.ErrNotRepository, repository, err)
	}
	if bare, _, err := g.run(ctx, invocation{dir: repository.String()}, "rev-parse", "--is-bare-repository"); err != nil || strings.TrimSpace(string(bare)) != "false" {
		return domain.GitHash{}, fmt.Errorf("gitrepo: %w: %s", task.ErrBareRepository, repository)
	}
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "rev-parse", "--verify", "--end-of-options", "refs/heads/"+branch.String()+"^{commit}")
	if err != nil {
		if ctx.Err() != nil {
			return domain.GitHash{}, err
		}
		return domain.GitHash{}, fmt.Errorf("gitrepo: %w: base branch %s: %w", task.ErrNoBranch, branch, err)
	}
	return domain.ParseGitHash(strings.TrimSpace(string(out)))
}

func (g *Git) commitExists(ctx context.Context, repository domain.Repository, commit domain.GitHash) bool {
	_, _, err := g.run(ctx, invocation{dir: repository.String()}, "cat-file", "-e", commit.String()+"^{commit}")
	return err == nil
}

func (g *Git) Head(ctx context.Context, root string, branch domain.Branch) (domain.Subject, error) {
	ref := "refs/heads/" + branch.String()
	out, _, err := g.run(ctx, invocation{dir: root}, "rev-parse", ref+"^{commit}", ref+"^{tree}")
	if err != nil {
		return domain.Subject{}, err
	}
	lines := strings.Fields(string(out))
	if len(lines) != 2 {
		return domain.Subject{}, fmt.Errorf("gitrepo: unexpected rev-parse output %q", out)
	}
	return domain.ParseSubject(lines[0], lines[1])
}

func (g *Git) Identity(ctx context.Context, repository domain.Repository) (string, error) {
	return g.commonDir(ctx, repository)
}

func (g *Git) Remote(ctx context.Context, repository domain.Repository) (string, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String()}, "config", "--get", "remote.origin.url")
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimSpace(string(out)), err
}
