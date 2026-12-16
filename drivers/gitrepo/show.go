package gitrepo

import (
	"context"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (g *Git) Show(ctx context.Context, root string, commit domain.GitHash, path string) (string, bool, error) {
	if path != "" {
		out, truncated, err := g.run(ctx, invocation{dir: root, limit: maxDiffBytes}, "cat-file", "blob", commit.String()+":"+path)
		if err != nil {
			return "", false, fmt.Errorf("gitrepo: read %s at %s: %w", path, commit, err)
		}
		return strings.ToValidUTF8(string(out), "�"), truncated, nil
	}
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: maxDiffBytes},
		"show", "--stat", "--patch", "--no-renames", "--no-ext-diff", "--no-textconv", "--text", "--no-color", commit.String(), "--")
	if err != nil {
		return "", false, err
	}
	return strings.ToValidUTF8(string(out), "�"), truncated, nil
}
