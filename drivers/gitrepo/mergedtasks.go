package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

const (
	mergeMessagePrefix = "Merge task "
	maxMergedTaskLog   = 8 << 20
)

func (g *Git) MergedTasks(ctx context.Context, root string, from, to domain.GitHash, paths []string) ([]integrate.MergedTask, error) {
	if err := cleanAbsolute(root); err != nil {
		return nil, err
	}
	var pathspecs []string
	for _, p := range paths {
		if filepath.IsLocal(p) && !hasControlRune(p) {
			pathspecs = append(pathspecs, ":(literal)"+p)
		}
	}
	if len(pathspecs) == 0 {
		return nil, nil
	}
	args := append([]string{"log", "--first-parent", "--merges", "-z", "--format=%x01%H%x00%s", "--name-only", from.String() + ".." + to.String(), "--"}, pathspecs...)
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: maxMergedTaskLog}, args...)
	if err != nil {
		return nil, fmt.Errorf("gitrepo: list the merges that changed the conflicting files: %w", err)
	}
	if truncated {
		return nil, errors.New("gitrepo: the list of merges is too large to read")
	}
	var merged []integrate.MergedTask
	for record := range bytes.SplitSeq(out, []byte{1}) {
		if m, ok := mergedTaskOf(record); ok {
			merged = append(merged, m)
		}
	}
	return merged, nil
}

func (g *Git) FirstParents(ctx context.Context, root string, from, to domain.GitHash) ([]integrate.ChainCommit, error) {
	if err := cleanAbsolute(root); err != nil {
		return nil, err
	}
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: maxMergedTaskLog}, "log", "--first-parent", "-z", "--format=%H%x01%P%x01%s", from.String()+".."+to.String(), "--")
	if err != nil {
		return nil, fmt.Errorf("gitrepo: list the commits of the goal branch: %w", err)
	}
	if truncated {
		return nil, errors.New("gitrepo: the list of commits of the goal branch is too large to read")
	}
	var chain []integrate.ChainCommit
	for record := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if record == "" {
			continue
		}
		fields := strings.SplitN(strings.TrimPrefix(record, "\n"), "\x01", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("gitrepo: unexpected commit line %q", record)
		}
		c, err := chainCommitOf(fields)
		if err != nil {
			return nil, err
		}
		chain = append(chain, c)
	}
	return chain, nil
}

func chainCommitOf(fields []string) (integrate.ChainCommit, error) {
	commit, err := domain.ParseGitHash(fields[0])
	if err != nil {
		return integrate.ChainCommit{}, err
	}
	c := integrate.ChainCommit{Commit: commit, Subject: fields[2]}
	for parent := range strings.FieldsSeq(fields[1]) {
		hash, err := domain.ParseGitHash(parent)
		if err != nil {
			return integrate.ChainCommit{}, err
		}
		c.Parents = append(c.Parents, hash)
	}
	return c, nil
}

func mergedTaskOf(record []byte) (integrate.MergedTask, bool) {
	fields := strings.Split(string(record), "\x00")
	if len(fields) < 3 {
		return integrate.MergedTask{}, false
	}
	if _, err := domain.ParseGitHash(fields[0]); err != nil {
		return integrate.MergedTask{}, false
	}
	token, ok := strings.CutPrefix(fields[1], mergeMessagePrefix)
	if !ok {
		return integrate.MergedTask{}, false
	}
	token, _, _ = strings.Cut(token, ":")
	id, err := domain.ParseTaskID(strings.TrimSpace(token))
	if err != nil {
		return integrate.MergedTask{}, false
	}
	var touched []string
	for i, path := range fields[2:] {
		if i == 0 {
			path = strings.TrimPrefix(path, "\n")
		}
		if path != "" && !hasControlRune(path) {
			touched = append(touched, path)
		}
	}
	return integrate.MergedTask{ID: id, Paths: touched}, len(touched) > 0
}

func hasControlRune(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f })
}
