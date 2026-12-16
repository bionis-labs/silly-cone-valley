package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxReportRunes  = 4000
	maxMergeMessage = 1000
	engineName      = "Silly-Cone Valley"
	engineEmail     = "engine@scv.local"
)

var ErrGoalDiverged = errors.New("gitrepo: the goal branch no longer descends from the goal's root base commit")

func cleanAbsolute(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return errors.New("gitrepo: the folder must be a clean absolute path")
	}
	return nil
}

func (g *Git) OpenGoalBranch(ctx context.Context, goal domain.GoalID, repository domain.Repository, rootBase domain.GitHash) (string, error) {
	root := repository.String()
	if err := cleanAbsolute(root); err != nil {
		return "", err
	}
	_, unlock, err := g.lock(ctx, repository)
	if err != nil {
		return "", err
	}
	defer unlock()
	if !g.commitExists(ctx, repository, rootBase) {
		return "", fmt.Errorf("%w: %s", task.ErrBaseMissing, rootBase)
	}
	if !g.branchExists(ctx, repository, goal.Branch()) {
		_, _, err := g.run(ctx, invocation{dir: root, retryOnLock: true}, "update-ref", "-m", "scv: goal branch", "refs/heads/"+goal.Branch().String(), rootBase.String(), zeroOID)
		return root, err
	}
	tip, err := g.Tip(ctx, root, goal.Branch())
	if err != nil {
		return "", fmt.Errorf("gitrepo: read the goal branch of %s: %w", root, err)
	}
	descends, err := g.reaches(ctx, root, rootBase, tip.Commit())
	if err != nil {
		return "", err
	}
	if !descends {
		return "", fmt.Errorf("%w: %s", ErrGoalDiverged, goal.Branch())
	}
	return root, nil
}

func (g *Git) Tip(ctx context.Context, root string, branch domain.Branch) (domain.Subject, error) {
	return g.Head(ctx, root, branch)
}

func (g *Git) Contains(ctx context.Context, root string, branch domain.Branch, commit domain.GitHash) (bool, error) {
	tip, err := g.Tip(ctx, root, branch)
	if err != nil {
		return false, err
	}
	return g.reaches(ctx, root, commit, tip.Commit())
}

func (g *Git) reaches(ctx context.Context, root string, ancestor, descendant domain.GitHash) (bool, error) {
	_, _, err := g.run(ctx, invocation{dir: root}, "merge-base", "--is-ancestor", ancestor.String(), descendant.String())
	return yesUnlessExit1(err)
}

func (g *Git) hasMergeBase(ctx context.Context, root string, a, b domain.GitHash) (bool, error) {
	_, _, err := g.run(ctx, invocation{dir: root}, "merge-base", a.String(), b.String())
	return yesUnlessExit1(err)
}

func yesUnlessExit1(err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func (g *Git) mergeIdentity(ctx context.Context, root string) []string {
	read := func(key, fallback string) string {
		out, _, err := g.run(ctx, invocation{dir: root}, "config", "--get", key)
		if value := strings.TrimSpace(string(out)); err == nil && value != "" && !strings.ContainsAny(value, "\n\r<>") {
			return value
		}
		return fallback
	}
	name, email := read("user.name", engineName), read("user.email", engineEmail)
	return []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + email, "GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + email}
}

func (g *Git) Merge(ctx context.Context, req integrate.MergeRequest) (integrate.MergeResult, error) {
	if err := g.checkMergeRequest(req); err != nil {
		return integrate.MergeResult{}, err
	}
	headOut, _, err := g.run(ctx, invocation{dir: req.Root}, "rev-parse", "--verify", "refs/heads/"+req.Branch.String()+"^{commit}")
	if err != nil {
		return integrate.MergeResult{}, err
	}
	head, err := domain.ParseGitHash(strings.TrimSpace(string(headOut)))
	if err != nil {
		return integrate.MergeResult{}, err
	}
	if head != req.Verified {
		return integrate.MergeResult{}, fmt.Errorf("%w: the branch is at %s, the verified commit is %s", integrate.ErrBranchMoved, head, req.Verified)
	}
	contained, err := g.reaches(ctx, req.Root, req.Verified, req.Onto.Commit())
	if err != nil {
		return integrate.MergeResult{}, err
	}
	if contained {
		return integrate.MergeResult{Merged: req.Onto, Contained: true}, nil
	}
	related, err := g.hasMergeBase(ctx, req.Root, req.Onto.Commit(), req.Verified)
	if err != nil {
		return integrate.MergeResult{}, err
	}
	if !related {
		return integrate.MergeResult{}, fmt.Errorf("%w: %s", integrate.ErrUnrelatedHistory, req.Branch)
	}
	forkPoint, err := g.requireSameForkPoint(ctx, req)
	if err != nil {
		return integrate.MergeResult{}, err
	}
	merged, err := g.mergeTrees(ctx, req)
	merged.ForkPoint = forkPoint
	return merged, err
}

func (g *Git) requireSameForkPoint(ctx context.Context, req integrate.MergeRequest) (domain.GitHash, error) {
	out, _, err := g.run(ctx, invocation{dir: req.Root}, "merge-base", "--all", req.Onto.Commit().String(), req.Verified.String())
	if err != nil {
		return domain.GitHash{}, err
	}
	meets := strings.Fields(string(out))
	if len(meets) != 1 {
		return domain.GitHash{}, fmt.Errorf("%w: the two branches have %d merge bases", integrate.ErrForkMoved, len(meets))
	}
	checked, _, err := g.run(ctx, invocation{dir: req.Root}, "merge-base", req.Base.String(), req.Verified.String())
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return domain.GitHash{}, fmt.Errorf("%w: the base %s is not in the history of %s", integrate.ErrForkMoved, req.Base, req.Verified)
	}
	if err != nil {
		return domain.GitHash{}, err
	}
	if got := strings.TrimSpace(string(checked)); got != meets[0] {
		return domain.GitHash{}, fmt.Errorf("%w: the engine would merge from %s, the diff was read from %s", integrate.ErrForkMoved, meets[0], got)
	}
	return domain.ParseGitHash(meets[0])
}

func (g *Git) checkMergeRequest(req integrate.MergeRequest) error {
	if err := cleanAbsolute(req.Root); err != nil {
		return err
	}
	if _, err := domain.ParseBranch(req.Branch.String()); err != nil {
		return fmt.Errorf("gitrepo: refuse to merge a branch that is not a usable name: %w", err)
	}
	if req.Onto == (domain.Subject{}) || req.Verified == (domain.GitHash{}) || req.Base == (domain.GitHash{}) {
		return errors.New("gitrepo: the merge needs the goal tip, the verified commit and the base its checks compared against")
	}
	message := strings.TrimSpace(req.Message)
	if message == "" || utf8.RuneCountInString(message) > maxMergeMessage || strings.ContainsRune(message, 0) {
		return errors.New("gitrepo: the merge message must be 1 to 1000 characters without a NUL character")
	}
	return nil
}

func (g *Git) mergeTrees(ctx context.Context, req integrate.MergeRequest) (integrate.MergeResult, error) {
	args := []string{"merge-tree", "--write-tree", "-z", "--name-only", req.Onto.Commit().String(), req.Verified.String()}
	if req.Attrs != (domain.GitHash{}) {
		args = slices.Insert(args, 0, "-c", "attr.tree="+req.Attrs.String())
	}
	out, truncated, err := g.run(ctx, invocation{dir: req.Root, tolerateExit1: true}, args...)
	if err != nil {
		return integrate.MergeResult{}, fmt.Errorf("gitrepo: merge the trees (git 2.38 or newer is needed): %w", err)
	}
	if truncated {
		return integrate.MergeResult{}, errors.New("gitrepo: the merge report is too large to read")
	}
	records := bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0})
	treeID, err := domain.ParseGitHash(string(records[0]))
	if err != nil {
		return integrate.MergeResult{}, fmt.Errorf("gitrepo: unexpected merge-tree output %q: %w", records[0], err)
	}
	if len(records) == 1 {
		return g.commitMerge(ctx, req, treeID)
	}
	conflicts, report := parseConflicts(records[1:])
	if len(conflicts) == 0 {
		return integrate.MergeResult{}, errors.New("gitrepo: the merge failed without naming a conflicting file")
	}
	return integrate.MergeResult{Conflicts: conflicts, Report: clipRunes(report, maxReportRunes)}, nil
}

func parseConflicts(records [][]byte) (paths []string, report string) {
	i := 0
	for ; i < len(records) && len(records[i]) > 0; i++ {
		paths = append(paths, cleanPath(records[i]))
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	var lines []string
	for i++; i < len(records); {
		count, err := strconv.Atoi(string(records[i]))
		text := i + count + 2
		if err != nil || count < 0 || text >= len(records) {
			break
		}
		lines = append(lines, strings.TrimSpace(cleanPath(records[text])))
		i = text + 1
	}
	if len(lines) == 0 {
		for _, p := range paths {
			lines = append(lines, "CONFLICT: "+p)
		}
	}
	return paths, strings.Join(lines, "\n")
}

func (g *Git) commitMerge(ctx context.Context, req integrate.MergeRequest, treeID domain.GitHash) (integrate.MergeResult, error) {
	identity := g.mergeIdentity(ctx, req.Root)
	out, _, err := g.run(ctx, invocation{dir: req.Root, env: identity}, "commit-tree", "--no-gpg-sign", treeID.String(), "-p", req.Onto.Commit().String(), "-p", req.Verified.String(), "-m", strings.TrimSpace(req.Message))
	if err != nil {
		return integrate.MergeResult{}, err
	}
	merged, err := domain.ParseSubject(strings.TrimSpace(string(out)), treeID.String())
	if err != nil {
		return integrate.MergeResult{}, err
	}
	return integrate.MergeResult{Merged: merged}, nil
}

func (g *Git) CanAdvance(ctx context.Context, root string, branch domain.Branch, from, to domain.GitHash) error {
	if err := cleanAbsolute(root); err != nil {
		return err
	}
	if out, err := g.checkedOutAt(ctx, root, branch); err != nil || out != "" {
		return errors.Join(err, checkedOut(branch, out))
	}
	tip, err := g.Tip(ctx, root, branch)
	if err != nil {
		return err
	}
	if tip.Commit() != from {
		return fmt.Errorf("gitrepo: the goal branch %s is at %s, not at %s where the merge was made, so it is not moved", branch, tip.Commit(), from)
	}
	descends, err := g.reaches(ctx, root, from, to)
	if err != nil {
		return err
	}
	if !descends {
		return fmt.Errorf("gitrepo: %s does not descend from %s, the goal branch is not moved", to, from)
	}
	return nil
}

func (g *Git) Advance(ctx context.Context, root string, branch domain.Branch, from, to domain.GitHash) error {
	if err := g.CanAdvance(ctx, root, branch, from, to); err != nil {
		return err
	}
	_, _, err := g.run(ctx, invocation{dir: root, retryOnLock: true}, "update-ref", "-m", "merge "+to.String(), "refs/heads/"+branch.String(), to.String(), from.String())
	return err
}

func (g *Git) RetireGoalBranch(ctx context.Context, repository domain.Repository, goal domain.GoalID, merged domain.GitHash) (bool, error) {
	root, branch := repository.String(), goal.Branch()
	_, unlock, err := g.lock(ctx, repository)
	if err != nil {
		return false, err
	}
	defer unlock()
	if !g.branchExists(ctx, repository, branch) {
		return false, nil
	}
	folder, err := g.checkedOutAt(ctx, root, branch)
	if err != nil {
		return false, err
	}
	if folder != "" {
		return false, fmt.Errorf("gitrepo: %s is checked out in %s, so it stays", branch, folder)
	}
	tip, err := g.Tip(ctx, root, branch)
	if err != nil {
		return false, err
	}
	if tip.Commit() != merged {
		return false, fmt.Errorf("gitrepo: %s is at %s, not at %s where its pull request was merged, so it stays", branch, tip.Commit(), merged)
	}
	_, _, err = g.run(ctx, invocation{dir: root, retryOnLock: true}, "update-ref", "--no-deref", "-m", "scv: pull request merged", "-d", "refs/heads/"+branch.String(), merged.String())
	return err == nil, err
}

func (g *Git) IsAncestor(ctx context.Context, root string, ancestor, descendant domain.GitHash) (bool, error) {
	if err := cleanAbsolute(root); err != nil {
		return false, err
	}
	return g.reaches(ctx, root, ancestor, descendant)
}

func clipRunes(s string, most int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	return string([]rune(s)[:most])
}

func (g *Git) checkedOutAt(ctx context.Context, root string, branch domain.Branch) (string, error) {
	repository, err := domain.ParseRepository(root)
	if err != nil {
		return "", err
	}
	entries, err := g.worktrees(ctx, repository)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.branch == branch.String() {
			return e.path, nil
		}
	}
	return "", nil
}

func checkedOut(branch domain.Branch, folder string) error {
	if folder == "" {
		return nil
	}
	return fmt.Errorf("%w: %s is checked out in %s, check out another branch there and the goal goes on", integrate.ErrBranchCheckedOut, branch, folder)
}
