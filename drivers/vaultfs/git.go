package vaultfs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const (
	emptyTree        = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	emptyHooksName   = "empty-hooks"
	excludesName     = "excludes"
	excludesText     = ".tmp-*\n"
	defaultTimeout   = 10 * time.Second
	defaultLockRetry = time.Second
	defaultOutput    = 16 << 20
	staleLockAge     = 60 * time.Second
	maxGitStderr     = 64 << 10
	maxHeadFile      = 256
	engineEmail      = "@scv.local"
)

type Git struct {
	PathEnv     string
	Scratch     string
	Now         func() time.Time
	CallTimeout time.Duration
	LockRetry   time.Duration
	LockWait    func(context.Context) error
	OutputLimit int
	Logger      *slog.Logger
}

var (
	ErrTampered = errors.New("vaultfs: the git folder of the vault was changed in a way the engine will not read")
	errTooMuch  = errors.New("the output is larger than the engine reads")
)

var (
	redirectingFiles = []string{"commondir", "config.worktree", "info/attributes", "objects/info/http-alternates"}
	fixedLocks       = []string{".git/index.lock", ".git/HEAD.lock"}
	unfinishedWork   = []struct{ marker, reason string }{
		{"MERGE_HEAD", "merge in progress"}, {"CHERRY_PICK_HEAD", "cherry-pick in progress"}, {"REVERT_HEAD", "revert in progress"},
		{"rebase-merge", "rebase in progress"}, {"rebase-apply", "rebase in progress"},
	}
)

const (
	reasonDetached  = "git is on a detached HEAD"
	reasonUntrusted = "git folder is not trusted"
	reasonBusy      = "git is busy"
	reasonTooLong   = "git took too long"
	reasonFailed    = "git failed"
)

func Reasons() []string {
	reasons := []string{reasonUntrusted, reasonBusy, reasonTooLong, reasonFailed, reasonDetached}
	for _, work := range unfinishedWork {
		if !slices.Contains(reasons, work.reason) {
			reasons = append(reasons, work.reason)
		}
	}
	return reasons
}

type unfinishedError struct{ reason, detail string }

func (e *unfinishedError) Error() string {
	return "vaultfs: " + e.reason + " in the vault: " + e.detail
}

type State = records.State

type identity struct{ name, email string }

func personOf(id string) identity { return identity{name: id, email: id + engineEmail} }

type gitError struct {
	args   []string
	stderr string
	err    error
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git %s: %v: %s", strings.Join(e.args, " "), e.err, strings.TrimSpace(e.stderr))
}

func (e *gitError) Unwrap() error { return e.err }

func (e *gitError) exitCode() int {
	if exit, ok := errors.AsType[*exec.ExitError](e.err); ok {
		return exit.ExitCode()
	}
	return -1
}

type claims struct {
	mu   sync.Mutex
	held map[string]int
}

func (c *claims) take(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held == nil {
		c.held = map[string]int{}
	}
	c.held[path]++
}

func (c *claims) drop(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held[path] > 1 {
		c.held[path]--
	} else {
		delete(c.held, path)
	}
}

type repo struct {
	root     *os.Root
	dir      string
	binary   string
	home     string
	hooks    string
	excludes string
	pathEnv  string
	now      func() time.Time
	timeout  time.Duration
	retry    time.Duration
	lockWait func(context.Context) error
	limit    int

	mu      sync.Mutex
	pending []write
	claims  claims

	problem atomic.Pointer[State]
	log     *slog.Logger
	waiting atomic.Int32
}

func newRepo(root *os.Root, dir string, g Git) (*repo, error) {
	binary, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("vaultfs: git is not installed: %w", err)
	}
	hooks := filepath.Join(g.Scratch, emptyHooksName)
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		return nil, fmt.Errorf("vaultfs: create the git scratch folder: %w", err)
	}
	excludes := filepath.Join(g.Scratch, excludesName)
	if err := os.WriteFile(excludes, []byte(excludesText), 0o600); err != nil {
		return nil, fmt.Errorf("vaultfs: write the engine's excludes file: %w", err)
	}
	r := &repo{
		root: root, dir: dir, binary: binary, home: g.Scratch, hooks: hooks, excludes: excludes, pathEnv: g.PathEnv,
		now: g.Now, timeout: g.CallTimeout, retry: g.LockRetry, lockWait: g.LockWait, limit: g.OutputLimit, log: g.Logger,
	}
	if r.now == nil {
		r.now = time.Now
	}
	if r.timeout <= 0 {
		r.timeout = defaultTimeout
	}
	if r.retry <= 0 {
		r.retry = defaultLockRetry
	}
	if r.limit <= 0 {
		r.limit = defaultOutput
	}
	return r, nil
}

func (r *repo) state() State {
	state := State{Waiting: int(r.waiting.Load())}
	if problem := r.problem.Load(); problem != nil {
		state.Problem, state.Detail = problem.Problem, problem.Detail
	}
	return state
}

func (r *repo) setProblem(err error) {
	var next State
	if err != nil {
		next = State{Problem: failureOf(err).Reason, Detail: err.Error()}
	}
	previous := r.problem.Swap(&next)
	if next.Detail != "" && r.log != nil && (previous == nil || previous.Detail != next.Detail) {
		r.log.Warn("vaultfs: the vault's git cannot be used", "reason", next.Problem, "error", next.Detail)
	}
}

func (r *repo) check() error {
	err := r.inspect()
	if err == nil {
		err = r.unfinished()
	}
	r.setProblem(err)
	return err
}

func (r *repo) inspect() error {
	info, err := r.root.Lstat(".git")
	if err != nil {
		return fmt.Errorf("%w: .git cannot be read: %w", ErrTampered, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: .git is not a folder", ErrTampered)
	}
	for _, name := range redirectingFiles {
		if _, err := r.root.Lstat(".git/" + name); err == nil {
			return fmt.Errorf("%w: .git/%s exists", ErrTampered, name)
		}
	}
	if head, err := r.root.Lstat(".git/HEAD"); err == nil && !head.Mode().IsRegular() {
		return fmt.Errorf("%w: .git/HEAD is not a regular file", ErrTampered)
	}
	return nil
}

func (r *repo) unfinished() error {
	for _, work := range unfinishedWork {
		if _, err := r.root.Lstat(".git/" + work.marker); err == nil {
			return &unfinishedError{reason: work.reason, detail: ".git/" + work.marker + " exists"}
		}
	}
	if _, kind := r.branchOfHead(); kind == headDetached {
		return &unfinishedError{reason: reasonDetached, detail: ".git/HEAD does not name a branch"}
	}
	return nil
}

type headKind int

const (
	headMissing headKind = iota
	headBranch
	headDetached
)

func (r *repo) branchOfHead() (string, headKind) {
	if info, err := r.root.Lstat(".git/HEAD"); err != nil || !info.Mode().IsRegular() {
		return "", headMissing
	}
	file, err := r.root.Open(".git/HEAD")
	if err != nil {
		return "", headMissing
	}
	defer file.Close()
	head, err := io.ReadAll(io.LimitReader(file, maxHeadFile))
	if err != nil {
		return "", headMissing
	}
	if ref, ok := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: refs/heads/"); ok && fs.ValidPath(ref) {
		return ref, headBranch
	}
	return "", headDetached
}

func (r *repo) lockFiles() []string {
	locks := slices.Clone(fixedLocks)
	if ref, kind := r.branchOfHead(); kind == headBranch {
		locks = append(locks, ".git/refs/heads/"+ref+".lock")
	}
	return locks
}

func (r *repo) clearStaleLocks() {
	for _, lock := range r.lockFiles() {
		if info, err := r.root.Lstat(lock); err == nil && r.now().Sub(info.ModTime()) > staleLockAge {
			_ = r.root.Remove(lock)
		}
	}
}

func (r *repo) overrides() []string {
	return []string{
		"-c", "core.hooksPath=" + r.hooks, "-c", "core.excludesFile=" + r.excludes, "-c", "core.fsmonitor=false", "-c", "commit.gpgsign=false",
		"-c", "commit.cleanup=whitespace", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "gpg.program=false", "-c", "gpg.ssh.program=false",
		"-c", "gpg.x509.program=false", "-c", "core.pager=cat", "-c", "diff.external=", "-c", "attr.tree=" + emptyTree,
		"-c", "core.attributesFile=/dev/null", "-c", "core.autocrlf=false", "-c", "core.sshCommand=false", "-c", "credential.helper=",
		"-c", "diff.noprefix=false", "-c", "diff.mnemonicPrefix=false", "-c", "diff.srcPrefix=a/", "-c", "diff.dstPrefix=b/", "-c", "diff.suppressBlankEmpty=false",
		"-c", "diff.context=3", "-c", "diff.interHunkContext=0", "-c", "diff.relative=false", "-c", "diff.algorithm=myers", "-c", "core.quotePath=true",
		"-c", "log.showSignature=false", "-c", "protocol.ext.allow=never", "-c", "i18n.commitEncoding=UTF-8", "-c", "i18n.logOutputEncoding=UTF-8",
	}
}

func (r *repo) env(author identity) []string {
	return []string{
		"PATH=" + r.pathEnv, "HOME=" + r.home, "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_ATTR_NOSYSTEM=1", "GIT_PAGER=cat", "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE=/dev/null", "GIT_NO_LAZY_FETCH=1",
		"GIT_ALLOW_PROTOCOL=none", "GIT_LITERAL_PATHSPECS=1", "GIT_DIR=" + filepath.Join(r.dir, ".git"), "GIT_WORK_TREE=" + r.dir,
		"GIT_AUTHOR_NAME=" + author.name, "GIT_AUTHOR_EMAIL=" + author.email, "GIT_COMMITTER_NAME=engine", "GIT_COMMITTER_EMAIL=engine" + engineEmail,
	}
}

type call struct {
	args   []string
	stdin  []byte
	author identity
}

func (r *repo) run(ctx context.Context, c call) ([]byte, error) {
	out, truncated, err := r.runCapped(ctx, c, r.limit)
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, &gitError{args: c.args, err: errTooMuch}
	}
	return out, nil
}

func (r *repo) runCapped(ctx context.Context, c call, limit int) ([]byte, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.binary, append(r.overrides(), c.args...)...)
	cmd.Dir = r.dir
	cmd.Env = r.env(authorOrEngine(c.author))
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = time.Second
	if c.stdin != nil {
		cmd.Stdin = bytes.NewReader(c.stdin)
	}
	stdout, stderr := &limitedBuffer{limit: limit}, &limitedBuffer{limit: maxGitStderr}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("%w: %w", ctx.Err(), err)
		}
		return stdout.buf.Bytes(), false, &gitError{args: c.args, stderr: stderr.buf.String(), err: err}
	}
	return stdout.buf.Bytes(), stdout.truncated, nil
}

func authorOrEngine(author identity) identity {
	if author.name == "" {
		return personOf("engine")
	}
	return author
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

func (r *repo) sleep(ctx context.Context) error {
	if r.lockWait != nil {
		return r.lockWait(ctx)
	}
	timer := time.NewTimer(r.retry)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func isLocked(err error) bool {
	failed, ok := errors.AsType[*gitError](err)
	return ok && (strings.Contains(failed.stderr, "index.lock") || strings.Contains(failed.stderr, "cannot lock ref"))
}

func (r *repo) retryingOnLock(ctx context.Context, do func() error) error {
	err := do()
	if !isLocked(err) {
		return err
	}
	if sleepErr := r.sleep(ctx); sleepErr != nil {
		return errors.Join(err, sleepErr)
	}
	return do()
}

func failureOf(err error) *records.CommitFailure {
	reason := reasonFailed
	var unfinished *unfinishedError
	switch {
	case errors.Is(err, ErrTampered):
		reason = reasonUntrusted
	case errors.As(err, &unfinished):
		reason = unfinished.reason
	case isLocked(err):
		reason = reasonBusy
	case errors.Is(err, context.DeadlineExceeded):
		reason = reasonTooLong
	}
	return &records.CommitFailure{Reason: reason, Cause: err}
}
