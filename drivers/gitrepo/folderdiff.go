package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	MaxFolderFileBytes = 64 << 10
	MaxFolderDiffBytes = 256 << 10
)

func (g *Git) FolderDiff(ctx context.Context, folder, backup string, changes domain.FolderChanges) (task.Diff, error) {
	diff := task.Diff{Truncated: changes.Left > 0}
	var text strings.Builder
	for _, c := range changes.FileChanges() {
		diff.Files = append(diff.Files, task.FileStat{Path: c.Path, Kind: c.Kind, InPlace: true})
		if text.Len() >= MaxFolderDiffBytes {
			diff.Truncated = true
			continue
		}
		section, err := g.folderSection(ctx, folder, backup, c)
		if err != nil {
			return task.Diff{}, err
		}
		text.WriteString(section)
	}
	diff.Text = strings.ToValidUTF8(text.String(), "�")
	return diff, nil
}

func (g *Git) folderSection(ctx context.Context, folder, backup string, c domain.FileChange) (string, error) {
	name := filepath.FromSlash(c.Path)
	header := "diff --git a/" + c.Path + " b/" + c.Path + "\n"
	before, after := os.DevNull, filepath.Join(folder, name)
	if kept := filepath.Join(backup, name); backup != "" && regularFile(kept) {
		before = kept
	}
	if c.Kind == domain.ChangeDeleted {
		after = os.DevNull
	}
	switch {
	case before == os.DevNull && after == os.DevNull:
		return header + "removed, and no copy was kept before it was removed\n", nil
	case c.Kind == domain.ChangeModified && before == os.DevNull:
		header += "no copy was kept before the change, so this is the whole file as it is now\n"
	}
	for _, p := range []string{before, after} {
		if note := unreadable(p); note != "" {
			return header + note + "\n", nil
		}
	}
	out, _, err := g.run(ctx, invocation{dir: folder, limit: 4 * MaxFolderFileBytes, tolerateExit1: true},
		"diff", "--no-index", "--no-ext-diff", "--no-textconv", "--no-color", "--", before, after)
	if err != nil {
		return "", fmt.Errorf("gitrepo: compare %s with its copy: %w", c.Path, err)
	}
	body := folderBody(string(out), c.Path)
	if body == "" {
		return header + "the same content as the copy kept before the change (its time or mode changed)\n", nil
	}
	return header + body, nil
}

func unreadable(path string) string {
	if path == os.DevNull {
		return ""
	}
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return "could not be read"
	case !info.Mode().IsRegular():
		return "not a regular file (a link or a special file), not shown"
	case info.Size() > MaxFolderFileBytes:
		return fmt.Sprintf("over %d KiB, not shown", MaxFolderFileBytes>>10)
	}
	return ""
}

func regularFile(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func folderBody(out, path string) string {
	lines := strings.SplitAfter(out, "\n")
	var body strings.Builder
	inHunks := false
	for i, line := range lines {
		switch {
		case i == 0 && strings.HasPrefix(line, "diff --git "):
		case inHunks:
			body.WriteString(line)
		case strings.HasPrefix(line, "--- "):
			body.WriteString(sideOf(line, "--- ", "a/", path))
		case strings.HasPrefix(line, "+++ "):
			body.WriteString(sideOf(line, "+++ ", "b/", path))
		case strings.HasPrefix(line, "Binary files "):
			body.WriteString("Binary files differ, not shown\n")
		case strings.HasPrefix(line, "@@"):
			inHunks = true
			body.WriteString(line)
		case strings.HasPrefix(line, "index "):
		default:
			body.WriteString(line)
		}
	}
	return body.String()
}

func sideOf(line, marker, prefix, path string) string {
	if strings.TrimSpace(strings.TrimPrefix(line, marker)) == os.DevNull {
		return marker + os.DevNull + "\n"
	}
	return marker + prefix + path + "\n"
}

func (g *Git) FolderLines(_ context.Context, folder, name string) (int, error) {
	if !filepath.IsLocal(name) {
		return 0, errors.New("it leaves the folder")
	}
	dir, err := os.OpenRoot(folder)
	if err != nil {
		return 0, err
	}
	defer dir.Close()
	info, err := dir.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0, errors.New("it does not exist in the folder")
	case err != nil:
		return 0, err
	case !info.Mode().IsRegular():
		return 0, errors.New("it is not a regular file")
	case info.Size() > maxCountedBytes:
		return 0, errors.New("it is too large to read")
	}
	file, err := dir.Open(name)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return countLines(file)
}
