package gitrepo

import (
	"context"
	"strings"
)

func (g *Git) CurrentBranch(ctx context.Context, folder string) (string, error) {
	out, _, err := g.run(ctx, invocation{dir: folder, tolerateExit1: true}, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
