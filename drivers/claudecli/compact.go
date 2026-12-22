package claudecli

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"os/exec"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func compactArgs(spec run.CompactSpec) []string {
	return []string{
		"-p", "/compact", "--output-format", "stream-json", "--verbose", "--resume", spec.Session, "--model", spec.Model,
		"--setting-sources", "", "--strict-mcp-config", "--tools", "", "--permission-mode", "default", "--no-chrome",
	}
}

func (r *Runtime) Compact(ctx context.Context, spec run.CompactSpec) (run.CompactResult, error) {
	if spec.Session == "" {
		return run.CompactResult{}, fmt.Errorf("%w: a compaction needs a session", run.ErrStartFailed)
	}
	if err := r.launchable(spec.Dir); err != nil {
		if err := r.launchableRegular(spec.Dir, spec.InPlace); err != nil {
			return run.CompactResult{}, fmt.Errorf("%w: %v", run.ErrStartFailed, err)
		}
	}
	dir := realPath(spec.Dir)
	mine, ok := r.claims.acquire(dir, spec.InPlace)
	if !ok {
		return run.CompactResult{}, fmt.Errorf("%w: a live session already uses %s or a folder inside or around it", run.ErrStartFailed, dir)
	}
	defer r.claims.release(mine)
	cmd := exec.CommandContext(ctx, r.binary, compactArgs(spec)...)
	cmd.Dir, cmd.Env = dir, r.environment([]string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.bareRepository", "GIT_CONFIG_VALUE_0=explicit"})
	cmd.SysProcAttr = groupAttrs()
	cmd.Cancel = func() error { killGroup(cmd.Process); return nil }
	cmd.WaitDelay = waitDelay
	out, err := cmd.Output()
	if err != nil {
		return run.CompactResult{}, fmt.Errorf("compact: %w", err)
	}
	return compactResultOf(out)
}

func compactResultOf(out []byte) (run.CompactResult, error) {
	for _, raw := range bytes.Split(out, []byte("\n")) {
		var l line
		if json.Unmarshal(raw, &l) != nil || l.Type != "system" || l.Subtype != "compact_boundary" {
			continue
		}
		var c compactBoundaryLine
		if err := json.Unmarshal(raw, &c); err != nil {
			return run.CompactResult{}, err
		}
		return run.CompactResult{Before: c.Metadata.PreTokens, After: c.Metadata.PostTokens}, nil
	}
	return run.CompactResult{}, fmt.Errorf("compact: the CLI reported no compaction")
}
