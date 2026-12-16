package workspacefs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const maxLinks = 255

type Workspaces struct{ root string }

func New(root string) *Workspaces { return &Workspaces{root: root} }

func (w *Workspaces) Create(_ context.Context, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return "", fmt.Errorf("%w: %q is not a folder name", run.ErrWorkspaceUnavailable, name)
	}
	dir := filepath.Join(w.root, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("%w: %v", run.ErrWorkspaceUnavailable, err)
	}
	resolved, err := resolve(dir)
	if err != nil {
		return "", fmt.Errorf("%w: %v", run.ErrWorkspaceUnavailable, err)
	}
	return resolved, nil
}

func (w *Workspaces) Locate(_ context.Context, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, filepath.Separator) {
		return "", fmt.Errorf("%w: %q is not a folder name", run.ErrWorkspaceUnavailable, name)
	}
	resolved, err := resolve(filepath.Join(w.root, name))
	if err != nil {
		return "", fmt.Errorf("%w: %v", run.ErrWorkspaceUnavailable, err)
	}
	return resolved, nil
}

func (w *Workspaces) Resolve(_ context.Context, root, path string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("%w: the workspace root %q is not absolute", run.ErrWorkspaceUnavailable, root)
	}
	if !filepath.IsAbs(path) {
		path = root + string(filepath.Separator) + path
	}
	resolved, err := resolve(path)
	if err != nil {
		return "", fmt.Errorf("%w: %v", run.ErrWorkspaceUnavailable, err)
	}
	return resolved, nil
}

func resolve(path string) (string, error) {
	resolved, queue := splitRoot(path)
	for links := 0; len(queue) > 0; {
		elem := queue[0]
		queue = queue[1:]
		switch elem {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, elem)
		info, err := os.Lstat(next)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			resolved = next
		case err != nil:
			return "", err
		case info.Mode()&fs.ModeSymlink != 0:
			if links++; links > maxLinks {
				return "", fmt.Errorf("too many symbolic links in %s", path)
			}
			target, err := os.Readlink(next)
			if err != nil {
				return "", err
			}
			if filepath.IsAbs(target) {
				resolved, target = splitRootOf(target)
			}
			queue = append(strings.Split(target, string(filepath.Separator)), queue...)
		default:
			resolved = next
		}
	}
	return resolved, nil
}

func splitRoot(path string) (string, []string) {
	root, rest := splitRootOf(path)
	return root, strings.Split(rest, string(filepath.Separator))
}

func splitRootOf(path string) (root, rest string) {
	volume := filepath.VolumeName(path)
	return volume + string(filepath.Separator), path[len(volume):]
}
