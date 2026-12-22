package gitrepo

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxDiffBytes     = 1 << 20
	maxCountedBlob   = 2 << 20
	estimatedLineLen = 40
	zeroOID          = "0000000000000000000000000000000000000000"
)

var errChangesTooLarge = errors.New("gitrepo: the change is too large to list, so it cannot be checked")

func cleanPath(raw []byte) string { return strings.ToValidUTF8(string(raw), "\ufffd") }

type rawChange struct {
	name, path       string
	kind             domain.ChangeKind
	oldMode, newMode string
	oldOID, newOID   string
}

func (g *Git) rawChanges(ctx context.Context, root string, base domain.GitHash, head domain.Subject) ([]rawChange, error) {
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: g.cutoff}, "diff-tree", "-r", "-z", "--raw", "--no-renames", "--no-ext-diff", "--no-textconv", "--text", base.String(), head.Commit().String())
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, errChangesTooLarge
	}
	return parseRaw(out)
}

func parseRaw(out []byte) ([]rawChange, error) {
	fields := bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0})
	var changes []rawChange
	for i := 0; i+1 < len(fields); i += 2 {
		meta := strings.Fields(string(fields[i]))
		if len(meta) != 5 {
			return nil, fmt.Errorf("gitrepo: unexpected diff-tree entry %q", fields[i])
		}
		changes = append(changes, rawChange{
			name: string(fields[i+1]), path: cleanPath(fields[i+1]), kind: changeKind(meta[4]),
			oldMode: strings.TrimPrefix(meta[0], ":"), newMode: meta[1], oldOID: meta[2], newOID: meta[3],
		})
	}
	return changes, nil
}

func changeKind(status string) domain.ChangeKind {
	switch status {
	case "A":
		return domain.ChangeAdded
	case "D":
		return domain.ChangeDeleted
	}
	return domain.ChangeModified
}

type lineCount struct {
	added, removed int
	binary         bool
}

func (g *Git) numstat(ctx context.Context, root string, base domain.GitHash, head domain.Subject) (map[string]lineCount, error) {
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: g.cutoff}, "diff-tree", "-r", "-z", "--numstat", "--no-renames", "--no-ext-diff", "--no-textconv", "--text", base.String(), head.Commit().String())
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, errChangesTooLarge
	}
	counts := map[string]lineCount{}
	for _, entry := range bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		parts := strings.SplitN(string(entry), "\t", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("gitrepo: unexpected numstat entry %q", entry)
		}
		if parts[0] == "-" && parts[1] == "-" {
			counts[cleanPath([]byte(parts[2]))] = lineCount{binary: true}
			continue
		}
		added, addedErr := strconv.Atoi(parts[0])
		removed, removedErr := strconv.Atoi(parts[1])
		if addedErr != nil || removedErr != nil {
			return nil, fmt.Errorf("gitrepo: git could not count the lines of %q", parts[2])
		}
		counts[cleanPath([]byte(parts[2]))] = lineCount{added: added, removed: removed}
	}
	return counts, nil
}

func (g *Git) forkPoint(ctx context.Context, root string, base domain.GitHash, head domain.Subject) (domain.GitHash, error) {
	out, _, err := g.run(ctx, invocation{dir: root}, "merge-base", base.String(), head.Commit().String())
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return base, nil
	}
	if err != nil {
		return domain.GitHash{}, err
	}
	return domain.ParseGitHash(strings.TrimSpace(string(out)))
}

func (g *Git) Changes(ctx context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error) {
	base, err := g.forkPoint(ctx, root, base, head)
	if err != nil {
		return nil, err
	}
	raw, err := g.rawChanges(ctx, root, base, head)
	if err != nil {
		return nil, err
	}
	counts, err := g.numstat(ctx, root, base, head)
	if err != nil {
		return nil, err
	}
	var oids []string
	for _, c := range raw {
		if c.kind != domain.ChangeAdded && c.oldOID != zeroOID {
			oids = append(oids, c.oldOID)
		}
	}
	lines, err := g.countLines(ctx, root, oids)
	if err != nil {
		return nil, err
	}
	changes := make([]domain.FileChange, 0, len(raw))
	for _, c := range raw {
		n := counts[c.path]
		changes = append(changes, domain.FileChange{Path: c.path, Kind: c.kind, LinesBefore: lines[c.oldOID], LinesAdded: n.added, LinesGone: n.removed, Binary: n.binary})
	}
	return changes, nil
}

func (g *Git) countLines(ctx context.Context, root string, oids []string) (map[string]int, error) {
	counts := map[string]int{}
	if len(oids) == 0 {
		return counts, nil
	}
	cmd := exec.CommandContext(ctx, g.binary, g.guarded([]string{"cat-file", "--batch"})...)
	cmd.Dir, cmd.Env = root, append(g.environment(), "GIT_ALLOW_PROTOCOL=none")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("gitrepo: cat-file stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("gitrepo: cat-file stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("gitrepo: start cat-file: %w", err)
	}
	var feeding sync.WaitGroup
	feeding.Go(func() {
		defer stdin.Close()
		for _, oid := range oids {
			if _, err := io.WriteString(stdin, oid+"\n"); err != nil {
				return
			}
		}
	})
	readErr := readBlobs(bufio.NewReader(stdout), oids, counts)
	if readErr != nil {
		_ = cmd.Process.Kill()
	}
	feeding.Wait()
	if err := cmd.Wait(); err != nil && readErr == nil {
		readErr = fmt.Errorf("gitrepo: cat-file: %w", err)
	}
	return counts, readErr
}

type batchHeader struct {
	oid, kind string
	size      int
	found     bool
}

func readBatchHeader(r *bufio.Reader) (batchHeader, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return batchHeader{}, fmt.Errorf("gitrepo: read cat-file header: %w", err)
	}
	fields := strings.Fields(line)
	if len(fields) != 3 {
		return batchHeader{}, nil
	}
	size, err := strconv.Atoi(fields[2])
	if err != nil {
		return batchHeader{}, fmt.Errorf("gitrepo: cat-file size %q: %w", fields[2], err)
	}
	return batchHeader{oid: fields[0], kind: fields[1], size: size, found: true}, nil
}

func readBlobs(r *bufio.Reader, oids []string, counts map[string]int) error {
	for _, oid := range oids {
		header, err := readBatchHeader(r)
		if err != nil {
			return err
		}
		if !header.found {
			counts[oid] = 0
			continue
		}
		size := header.size
		if header.kind != "blob" {
			if _, err := io.CopyN(io.Discard, r, int64(size)+1); err != nil {
				return fmt.Errorf("gitrepo: skip object: %w", err)
			}
			counts[oid] = 0
			continue
		}
		if size > maxCountedBlob {
			if _, err := io.CopyN(io.Discard, r, int64(size)+1); err != nil {
				return fmt.Errorf("gitrepo: skip blob: %w", err)
			}
			counts[oid] = size / estimatedLineLen
			continue
		}
		body := make([]byte, size+1)
		if _, err := io.ReadFull(r, body); err != nil {
			return fmt.Errorf("gitrepo: read blob: %w", err)
		}
		if bytes.IndexByte(body[:size], 0) >= 0 {
			counts[oid] = 0
			continue
		}
		counts[oid] = bytes.Count(body[:size], []byte{'\n'})
		if size > 0 && body[size-1] != '\n' {
			counts[oid]++
		}
	}
	return nil
}

func (g *Git) Diff(ctx context.Context, root string, base domain.GitHash, head domain.Subject) (task.Diff, error) {
	changes, err := g.Changes(ctx, root, base, head)
	if err != nil {
		return task.Diff{}, err
	}
	if base, err = g.forkPoint(ctx, root, base, head); err != nil {
		return task.Diff{}, err
	}
	text, truncated, err := g.run(ctx, invocation{dir: root, limit: maxDiffBytes},
		"diff-tree", "-r", "-p", "--no-renames", "--no-ext-diff", "--no-textconv", "--text", "--no-color", base.String(), head.Commit().String())
	if err != nil {
		return task.Diff{}, err
	}
	diff := task.Diff{Text: strings.ToValidUTF8(string(text), "�"), Truncated: truncated}
	for _, c := range changes {
		diff.Files = append(diff.Files, task.FileStat{Path: c.Path, Kind: c.Kind, Added: c.LinesAdded, Removed: c.LinesGone})
	}
	return diff, nil
}
