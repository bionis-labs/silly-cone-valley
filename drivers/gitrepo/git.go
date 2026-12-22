package gitrepo

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	emptyHooksName = "empty-hooks"
	emptyTree      = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
)

type Git struct {
	binary  string
	hooks   string
	env     []string
	cutoff  int
	scratch string
	locks   *repositoryLocks
}

type repositoryLocks struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func (l *repositoryLocks) of(common string) *sync.Mutex {
	l.mu.Lock()
	defer l.mu.Unlock()
	lock, ok := l.locks[common]
	if !ok {
		lock = &sync.Mutex{}
		l.locks[common] = lock
	}
	return lock
}

func New(scratch string, env []string) (*Git, error) {
	binary, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("gitrepo: git is not installed: %w", err)
	}
	hooks := filepath.Join(scratch, emptyHooksName)
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		return nil, fmt.Errorf("gitrepo: create scratch folder: %w", err)
	}
	return &Git{binary: binary, hooks: hooks, env: slices.Clone(env), locks: &repositoryLocks{locks: map[string]*sync.Mutex{}}}, nil
}

func (g *Git) WithChangeLimit(bytes int) *Git {
	copied := *g
	copied.cutoff = bytes
	return &copied
}

type commandError struct {
	args   []string
	stderr string
	err    error
}

func (e *commandError) Error() string {
	return fmt.Sprintf("git %s: %v: %s", strings.Join(e.args, " "), e.err, strings.TrimSpace(e.stderr))
}

func (e *commandError) Unwrap() error { return e.err }

func (g *Git) quiet() []string {
	return []string{"-c", "core.hooksPath=" + g.hooks, "-c", "core.fsmonitor=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "color.ui=false", "-c", "core.pager=cat"}
}

func (g *Git) guarded(args []string) []string {
	return slices.Concat(g.quiet(), []string{
		"-c", "diff.external=", "-c", "diff.submodule=short", "-c", "protocol.ext.allow=never", "-c", "attr.tree=" + emptyTree,
		"-c", "core.sshCommand=false", "-c", "credential.helper=", "-c", "log.showSignature=false", "-c", "format.pretty=medium",
		"-c", "gpg.program=false", "-c", "gpg.ssh.program=false", "-c", "gpg.x509.program=false",
	}, args)
}

func (g *Git) environment() []string {
	return append(slices.Clone(g.env), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_PAGER=cat", "GIT_NO_REPLACE_OBJECTS=1", "GIT_NO_LAZY_FETCH=1")
}

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	kept := p
	if room := b.limit - b.buf.Len(); len(p) > room {
		b.truncated = true
		kept = p[:max(room, 0)]
	}
	b.buf.Write(kept)
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte { return b.buf.Bytes() }

func (b *limitedBuffer) String() string { return b.buf.String() }

type invocation struct {
	dir           string
	checkout      bool
	limit         int
	protocols     string
	env           []string
	stdin         string
	tolerateExit1 bool
	stderrTo      *string
	retryOnLock   bool
	waitDelay     time.Duration
}

const (
	lockTries   = 3
	lockBackoff = 250 * time.Millisecond
)

func (g *Git) run(ctx context.Context, in invocation, args ...string) (stdout []byte, truncated bool, err error) {
	for try := 1; ; try++ {
		stdout, truncated, err = g.runOnce(ctx, in, args)
		if err == nil || !in.retryOnLock || try == lockTries || !lockedOut(err) {
			return stdout, truncated, err
		}
		select {
		case <-time.After(lockBackoff << (try - 1)):
		case <-ctx.Done():
			return stdout, truncated, err
		}
	}
}

func lockedOut(err error) bool {
	failed, ok := errors.AsType[*commandError](err)
	return ok && strings.Contains(failed.stderr, ".lock") && (strings.Contains(failed.stderr, "Unable to create") || strings.Contains(failed.stderr, "File exists"))
}

func (g *Git) runOnce(ctx context.Context, in invocation, args []string) (stdout []byte, truncated bool, err error) {
	full := g.guarded(args)
	if in.checkout {
		full = slices.Concat(g.quiet(), args)
	}
	cmd := exec.CommandContext(ctx, g.binary, full...)
	cmd.Dir = in.dir
	cmd.WaitDelay = in.waitDelay
	cmd.Env = append(g.environment(), "GIT_ALLOW_PROTOCOL="+cmp.Or(in.protocols, "none"))
	cmd.Env = append(cmd.Env, in.env...)
	if in.stdin != "" {
		cmd.Stdin = strings.NewReader(in.stdin)
	}
	out := &limitedBuffer{limit: cmp.Or(in.limit, defaultLimit)}
	var stderr limitedBuffer
	stderr.limit = 64 << 10
	cmd.Stdout, cmd.Stderr = out, &stderr
	err = cmd.Run()
	if in.stderrTo != nil {
		*in.stderrTo = stderr.String()
	}
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && in.tolerateExit1 && exit.ExitCode() == 1 {
			return out.Bytes(), out.truncated, nil
		}
		if _, ok := errors.AsType[*exec.ExitError](err); ok || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, false, &commandError{args: args, stderr: stderr.String(), err: err}
		}
		return nil, false, fmt.Errorf("gitrepo: run git: %w", err)
	}
	return out.Bytes(), out.truncated, nil
}

const defaultLimit = 16 << 20
