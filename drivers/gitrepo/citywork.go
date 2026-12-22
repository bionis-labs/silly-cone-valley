package gitrepo

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

var errCityTooLarge = errors.New("gitrepo: the change is too large for the city to read")

func (g *Git) whole(ctx context.Context, in invocation, args ...string) ([]byte, error) {
	in.limit = cmp.Or(in.limit, maxCityBytes)
	out, truncated, err := g.run(ctx, in, args...)
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, errCityTooLarge
	}
	return out, nil
}

func (g *Git) diffOnCopiedIndex(ctx context.Context, dir string, args ...string) ([]byte, error) {
	located, err := g.whole(ctx, invocation{dir: dir}, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return nil, err
	}
	index := strings.TrimSuffix(string(located), "\n")
	info, err := os.Stat(index)
	if err != nil {
		return nil, fmt.Errorf("gitrepo: find the index: %w", err)
	}
	content, err := os.ReadFile(index)
	if err != nil {
		return nil, fmt.Errorf("gitrepo: read the index: %w", err)
	}
	folder, err := os.MkdirTemp(filepath.Dir(g.hooks), "index-*")
	if err != nil {
		return nil, fmt.Errorf("gitrepo: create a folder for the index: %w", err)
	}
	defer os.RemoveAll(folder)
	copied := filepath.Join(folder, "index")
	if err := os.WriteFile(copied, content, 0o600); err != nil {
		return nil, fmt.Errorf("gitrepo: copy the index: %w", err)
	}
	if err := os.Chtimes(copied, info.ModTime(), info.ModTime()); err != nil {
		return nil, fmt.Errorf("gitrepo: date the copied index: %w", err)
	}
	return g.whole(ctx, invocation{dir: dir, env: []string{"GIT_INDEX_FILE=" + copied}}, slices.Concat(
		[]string{"-c", "diff.autoRefreshIndex=true", "diff", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--ignore-submodules=all"}, args)...)
}

func regularMode(mode string) bool { return strings.HasPrefix(mode, "100") }

type before struct{ present, regular bool }

func (g *Git) Uncommitted(ctx context.Context, dir string, base domain.GitHash) ([]city.Change, error) {
	out, err := g.diffOnCopiedIndex(ctx, dir, "--raw", base.String())
	if err != nil {
		return nil, err
	}
	raw, err := parseRaw(out)
	if err != nil {
		return nil, err
	}
	untracked, err := g.whole(ctx, invocation{dir: dir}, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	found := map[string]before{}
	for name := range bytes.SplitSeq(untracked, []byte{0}) {
		if len(name) > 0 {
			found[string(name)] = before{}
		}
	}
	for _, c := range raw {
		was := found[c.name]
		found[c.name] = before{present: was.present || c.kind != domain.ChangeAdded, regular: was.regular || regularMode(c.oldMode)}
	}
	changes := []city.Change{}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		change := city.Change{Path: cleanPath([]byte(name)), Kind: domain.ChangeAdded}
		info, err := os.Lstat(filepath.Join(dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			if !found[name].regular {
				continue
			}
			change.Kind = domain.ChangeDeleted
		case err != nil:
			return nil, fmt.Errorf("gitrepo: size of a changed file: %w", err)
		case !info.Mode().IsRegular():
			continue
		default:
			change.Size = info.Size()
			if found[name].present {
				change.Kind = domain.ChangeModified
			}
		}
		changes = append(changes, change)
	}
	return changes, nil
}

func (g *Git) Committed(ctx context.Context, root string, base, head domain.GitHash) ([]city.Change, error) {
	out, err := g.whole(ctx, invocation{dir: root}, "diff-tree", "-r", "-z", "--raw", "--no-renames", "--no-ext-diff", "--no-textconv", base.String(), head.String())
	if err != nil {
		return nil, err
	}
	raw, err := parseRaw(out)
	if err != nil {
		return nil, err
	}
	changes, gone := []city.Change{}, []city.Change{}
	var blobs strings.Builder
	for _, c := range raw {
		switch {
		case c.kind == domain.ChangeDeleted:
			if regularMode(c.oldMode) {
				gone = append(gone, city.Change{Path: c.path, Kind: c.kind})
			}
		case regularMode(c.newMode):
			changes = append(changes, city.Change{Path: c.path, Kind: c.kind})
			blobs.WriteString(c.newOID + "\n")
		}
	}
	if len(changes) == 0 {
		return gone, nil
	}
	sizes, err := g.whole(ctx, invocation{dir: root, stdin: blobs.String()}, "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(sizes), "\n"), "\n")
	if len(lines) != len(changes) {
		return nil, fmt.Errorf("gitrepo: cat-file gave %d sizes for %d files", len(lines), len(changes))
	}
	for i, line := range lines {
		if changes[i].Size, err = strconv.ParseInt(line, 10, 64); err != nil {
			return nil, fmt.Errorf("gitrepo: cat-file size %q: %w", line, err)
		}
	}
	return append(changes, gone...), nil
}

func (g *Git) Differing(ctx context.Context, root string, base domain.GitHash) (map[string]bool, error) {
	out, err := g.diffOnCopiedIndex(ctx, root, "--name-only", base.String())
	if err != nil {
		return nil, err
	}
	names := map[string]bool{}
	for name := range bytes.SplitSeq(out, []byte{0}) {
		if len(name) > 0 {
			names[cleanPath(name)] = true
		}
	}
	return names, nil
}

func (g *Git) HeadOf(ctx context.Context, root string) (domain.GitHash, error) {
	out, err := g.whole(ctx, invocation{dir: root}, "rev-parse", "HEAD")
	if err != nil {
		return domain.GitHash{}, err
	}
	return domain.ParseGitHash(strings.TrimSpace(string(out)))
}
