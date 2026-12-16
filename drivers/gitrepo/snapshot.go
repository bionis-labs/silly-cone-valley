package gitrepo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const snapshotTries = 20

var noSubmodules = []string{"-c", "diff.ignoreSubmodules=all", "-c", "status.submoduleSummary=false", "-c", "submodule.recurse=false"}

func (g *Git) snapshot(ctx context.Context, worktree string, parent domain.GitHash, message string) (domain.GitHash, error) {
	scratch, err := os.MkdirTemp("", "scv-snapshot-")
	if err != nil {
		return domain.GitHash{}, fmt.Errorf("gitrepo: make a temporary index: %w", err)
	}
	defer os.RemoveAll(scratch)
	in := invocation{dir: worktree, env: []string{"GIT_INDEX_FILE=" + filepath.Join(scratch, "index")}}
	if _, _, err := g.run(ctx, in, "read-tree", parent.String()); err != nil {
		return domain.GitHash{}, fmt.Errorf("gitrepo: start the snapshot from %s: %w", parent, err)
	}
	stage := in
	stage.tolerateExit1, stage.checkout = true, true
	if _, _, err := g.run(ctx, stage, slices.Concat(noSubmodules, []string{"add", "-A", "--ignore-errors", "--"})...); err != nil {
		return domain.GitHash{}, fmt.Errorf("gitrepo: stage the working tree in a temporary index: %w", err)
	}
	tree, _, err := g.run(ctx, in, "write-tree")
	if err != nil {
		return domain.GitHash{}, err
	}
	in.env = append(in.env, engineIdentity()...)
	commit, _, err := g.run(ctx, in, "commit-tree", "--no-gpg-sign", strings.TrimSpace(string(tree)), "-p", parent.String(), "-m", message)
	if err != nil {
		return domain.GitHash{}, err
	}
	return domain.ParseGitHash(strings.TrimSpace(string(commit)))
}

func engineIdentity() []string {
	return []string{"GIT_AUTHOR_NAME=" + engineName, "GIT_AUTHOR_EMAIL=" + engineEmail, "GIT_COMMITTER_NAME=" + engineName, "GIT_COMMITTER_EMAIL=" + engineEmail}
}
