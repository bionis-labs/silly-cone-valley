package gitrepo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	maxCountedBytes = 64 << 20
	modeExecutable  = "100755"
	modeSymlink     = "120000"
	modeGitlink     = "160000"
)

type treeEntry struct {
	mode string
	oid  string
	path string
}

func parseTreeEntries(out []byte) ([]treeEntry, error) {
	var entries []treeEntry
	for _, record := range bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		if len(record) == 0 {
			continue
		}
		meta, name, ok := bytes.Cut(record, []byte{'\t'})
		fields := strings.Fields(string(meta))
		if !ok || len(fields) != 3 {
			return nil, fmt.Errorf("gitrepo: unexpected ls-tree entry %q", record)
		}
		if entersGitFolder(string(name)) {
			return nil, fmt.Errorf("gitrepo: the commit writes %q inside a git folder", name)
		}
		entries = append(entries, treeEntry{mode: fields[0], oid: fields[2], path: string(name)})
	}
	return entries, nil
}

func entersGitFolder(name string) bool {
	for component := range strings.SplitSeq(name, "/") {
		visible := strings.Map(func(r rune) rune {
			if hfsIgnorable(r) {
				return -1
			}
			return r
		}, component)
		if strings.EqualFold(visible, ".git") || strings.EqualFold(visible, "git~1") {
			return true
		}
	}
	return false
}

func hfsIgnorable(r rune) bool {
	return r >= 0x200c && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x206a && r <= 0x206f || r == 0xfeff
}

func (g *Git) LineCount(ctx context.Context, root string, commit domain.GitHash, name string) (int, error) {
	if !filepath.IsLocal(name) {
		return 0, errors.New("it leaves the commit")
	}
	listed, _, err := g.run(ctx, invocation{dir: root}, "ls-tree", "-z", commit.String(), "--", filepath.ToSlash(name))
	if err != nil {
		return 0, err
	}
	entries, err := parseTreeEntries(listed)
	if err != nil || len(entries) != 1 || entries[0].path != filepath.ToSlash(name) {
		return 0, errors.New("it does not exist in the commit")
	}
	if entries[0].mode != "100644" && entries[0].mode != modeExecutable {
		return 0, errors.New("it is not a regular file")
	}
	body, truncated, err := g.run(ctx, invocation{dir: root, limit: maxCountedBytes}, "cat-file", "blob", entries[0].oid)
	if err != nil {
		return 0, err
	}
	if truncated {
		return 0, errors.New("it is too large to read")
	}
	return countLines(bytes.NewReader(body))
}

func countLines(r io.Reader) (int, error) {
	reader := bufio.NewReader(r)
	lines, last := 0, byte('\n')
	for {
		chunk, err := reader.ReadSlice('\n')
		if len(chunk) > 0 {
			last = chunk[len(chunk)-1]
			if last == '\n' {
				lines++
			}
		}
		switch {
		case err == nil || errors.Is(err, bufio.ErrBufferFull):
		case errors.Is(err, io.EOF):
			if last != '\n' {
				lines++
			}
			return lines, nil
		default:
			return 0, err
		}
	}
}
