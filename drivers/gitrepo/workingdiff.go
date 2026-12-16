package gitrepo

import (
	"bytes"
	"context"
	"os"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	maxWorkingDiffBytes = 512 << 10
	maxUntrackedFiles   = 8
)

func (g *Git) WorkingDiff(ctx context.Context, folder string, base domain.GitHash) (string, error) {
	if _, err := os.Stat(folder); err != nil {
		return "", nil
	}
	tracked, _, err := g.run(ctx, invocation{dir: folder, limit: maxWorkingDiffBytes},
		"diff", "-U2", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color", base.String(), "--")
	if err != nil {
		return "", err
	}
	listed, _, err := g.run(ctx, invocation{dir: folder, limit: maxWorkingDiffBytes}, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return "", err
	}
	var out strings.Builder
	out.Write(tracked)
	for i, name := range bytes.Split(bytes.TrimSuffix(listed, []byte{0}), []byte{0}) {
		if len(name) == 0 || i == maxUntrackedFiles {
			break
		}
		text, _, err := g.run(ctx, invocation{dir: folder, limit: maxWorkingDiffBytes, tolerateExit1: true},
			"diff", "--no-index", "-U2", "--no-ext-diff", "--no-textconv", "--no-color", "--", os.DevNull, string(name))
		if err != nil {
			return "", err
		}
		out.Write(text)
	}
	return out.String(), nil
}
