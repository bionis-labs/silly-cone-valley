package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

const (
	maxCopiedFiles     = 5
	maxCopiedFileBytes = 64 << 10
	copiedFolder       = "other"
)

func (g *Git) CopyFromGoal(ctx context.Context, root string, commit domain.GitHash, paths []string, dir string) ([]string, error) {
	if !domain.IsEngineWorktree(dir) {
		return nil, fmt.Errorf("gitrepo: %s is not a worktree of the engine", dir)
	}
	if err := cleanAbsolute(root); err != nil {
		return nil, err
	}
	wanted := wantedFiles(paths)
	if len(wanted) == 0 {
		return nil, nil
	}
	sandboxed, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("gitrepo: open the checkout: %w", err)
	}
	defer sandboxed.Close()
	if _, err := sandboxed.Lstat(copiedFolder); err == nil {
		return nil, room.ErrOtherFolderTaken
	}
	found, err := g.namedEntries(ctx, root, commit, wanted)
	if err != nil {
		return nil, err
	}
	var copied []string
	for _, name := range wanted {
		entry, ok := found[name]
		if !ok {
			continue
		}
		copiedName, err := g.copyBlob(ctx, root, sandboxed, entry)
		if err != nil {
			return nil, errors.Join(err, sandboxed.RemoveAll(copiedFolder))
		}
		if copiedName != "" {
			copied = append(copied, copiedName)
		}
	}
	return copied, nil
}

func wantedFiles(paths []string) []string {
	var wanted []string
	for _, p := range paths[:min(len(paths), maxCopiedFiles)] {
		name := path.Clean(p)
		if filepath.IsLocal(p) && !strings.ContainsRune(p, 0) && !slices.Contains(wanted, name) {
			wanted = append(wanted, name)
		}
	}
	return wanted
}

func (g *Git) namedEntries(ctx context.Context, root string, commit domain.GitHash, names []string) (map[string]treeEntry, error) {
	args := append([]string{"ls-tree", "-z", "--full-tree", commit.String(), "--"}, names...)
	out, _, err := g.run(ctx, invocation{dir: root, limit: 1 << 20}, args...)
	if err != nil {
		return nil, fmt.Errorf("gitrepo: look up the named files: %w", err)
	}
	entries, err := parseTreeEntries(out)
	if err != nil {
		return nil, err
	}
	found := make(map[string]treeEntry, len(entries))
	for _, e := range entries {
		if slices.Contains(names, e.path) {
			found[e.path] = e
		}
	}
	return found, nil
}

func (g *Git) copyBlob(ctx context.Context, root string, into *os.Root, e treeEntry) (string, error) {
	if e.mode != "100644" && e.mode != modeExecutable {
		return "", nil
	}
	body, truncated, err := g.run(ctx, invocation{dir: root, limit: maxCopiedFileBytes}, "cat-file", "blob", e.oid)
	if err != nil {
		return "", fmt.Errorf("gitrepo: read %s: %w", e.path, err)
	}
	if truncated {
		return "", nil
	}
	target := path.Join(copiedFolder, e.path)
	if err := into.MkdirAll(path.Dir(target), 0o700); err != nil {
		return "", wrapEntry(e, err)
	}
	file, err := into.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", wrapEntry(e, err)
	}
	_, writeErr := file.Write(body)
	return e.path, errors.Join(wrapEntry(e, writeErr), file.Close())
}

func wrapEntry(e treeEntry, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("gitrepo: copy %q: %w", e.path, err)
}
