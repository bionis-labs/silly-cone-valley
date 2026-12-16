package vaultfs

import (
	"context"
	"errors"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const maxDiffBytes = 256 << 10

var diffOptions = []string{
	"--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", "--text", "--no-relative", "--unified=3", "--inter-hunk-context=0",
	"--src-prefix=a/", "--dst-prefix=b/", "--end-of-options",
}

func (v *Vault) Diff(ctx context.Context, p, commit string) (records.RevisionDiff, error) {
	if _, err := recordIDOf(p); err != nil {
		return records.RevisionDiff{}, err
	}
	hash, err := domain.ParseGitHash(commit)
	if err != nil {
		return records.RevisionDiff{}, err
	}
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.inspect(); err != nil {
		return records.RevisionDiff{}, err
	}
	unborn, err := r.unborn(ctx)
	if err != nil {
		return records.RevisionDiff{}, err
	}
	if unborn {
		return records.RevisionDiff{}, domain.NotFound("revision", hash)
	}
	out, err := r.run(ctx, call{args: followArgs(p, 0)})
	if err != nil {
		return records.RevisionDiff{}, err
	}
	step, ok := stepOf(followed(out, p), hash.String())
	if !ok {
		return records.RevisionDiff{}, domain.NotFound("revision", hash)
	}
	args, err := r.diffArgs(ctx, step)
	if err != nil {
		return records.RevisionDiff{}, err
	}
	text, truncated, err := r.runCapped(ctx, call{args: args}, maxDiffBytes)
	if errors.Is(err, context.DeadlineExceeded) {
		if len(text) == 0 {
			return records.RevisionDiff{}, records.ErrBusy
		}
		err, truncated = nil, true
	}
	if err != nil {
		return records.RevisionDiff{}, err
	}
	return records.RevisionDiff{Commit: step.revision.Commit, Text: strings.ToValidUTF8(string(text), "�"), Truncated: truncated}, nil
}

func stepOf(steps []logStep, commit string) (logStep, bool) {
	for _, step := range steps {
		if step.revision.Commit == commit {
			return step, true
		}
	}
	return logStep{}, false
}

func (r *repo) diffArgs(ctx context.Context, step logStep) ([]string, error) {
	commit := step.revision.Commit
	args := append([]string{"diff"}, diffOptions...)
	if step.kind == stepCreated {
		return append(args, emptyTree, commit, "--", step.to), nil
	}
	parent, err := r.parentOrEmpty(ctx, commit)
	if err != nil {
		return nil, err
	}
	if step.kind == stepMoved {
		return append(args, parent+":"+step.from, commit+":"+step.to), nil
	}
	return append(args, parent, commit, "--", step.to), nil
}

func (r *repo) parentOrEmpty(ctx context.Context, commit string) (string, error) {
	out, err := r.run(ctx, call{args: []string{"rev-list", "--parents", "-n", "1", "--end-of-options", commit}})
	if err != nil {
		return "", err
	}
	if fields := strings.Fields(string(out)); len(fields) > 1 {
		return fields[1], nil
	}
	return emptyTree, nil
}
