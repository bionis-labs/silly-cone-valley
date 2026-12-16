package gittest

import (
	"context"
	"os/exec"
	"slices"
)

var Flags = []string{"-c", "gc.auto=0", "-c", "maintenance.auto=false"}

func Command(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "git", slices.Concat(Flags, args)...)
}
