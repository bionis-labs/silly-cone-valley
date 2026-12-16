package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type ResearchRequest struct {
	Repository domain.Repository
	Task       domain.TaskID
	Base       domain.GitHash
}

func (g *Git) PrepareResearch(ctx context.Context, req ResearchRequest) (domain.GitHash, error) {
	root, branch := req.Repository.String(), req.Task.Branch()
	exists, started := g.branchExists(ctx, req.Repository, branch), req.Base != (domain.GitHash{})
	switch {
	case exists && started:
		return g.openResearch(ctx, root, branch, req.Base)
	case started:
		return domain.GitHash{}, fmt.Errorf("gitrepo: the task started on %s but its report branch %s is gone", req.Base, branch)
	case exists:
		if err := g.DeleteBranch(ctx, req.Repository, branch); err != nil {
			return domain.GitHash{}, fmt.Errorf("gitrepo: remove the report branch of a task that never started: %w", err)
		}
	}
	first, err := g.commitTree(ctx, root, nil, "", "research: start", engineName, engineEmail)
	if err != nil {
		return domain.GitHash{}, err
	}
	if _, _, err := g.run(ctx, invocation{dir: root, retryOnLock: true}, "update-ref", "refs/heads/"+branch.String(), first.String(), zeroOID); err != nil {
		return domain.GitHash{}, err
	}
	return first, nil
}

func (g *Git) openResearch(ctx context.Context, root string, branch domain.Branch, base domain.GitHash) (domain.GitHash, error) {
	roots, _, err := g.run(ctx, invocation{dir: root}, "rev-list", "--max-parents=0", "refs/heads/"+branch.String())
	if err != nil {
		return domain.GitHash{}, err
	}
	if strings.TrimSpace(string(roots)) != base.String() {
		return domain.GitHash{}, fmt.Errorf("gitrepo: the base commit %s of the task is not the first commit of its report branch", base)
	}
	return base, nil
}

func (g *Git) commitTree(ctx context.Context, root string, parent *domain.GitHash, tree, message, authorName, authorEmail string) (domain.GitHash, error) {
	if tree == "" {
		out, _, err := g.run(ctx, invocation{dir: root}, "mktree")
		if err != nil {
			return domain.GitHash{}, err
		}
		tree = strings.TrimSpace(string(out))
	}
	args := []string{"commit-tree", "--no-gpg-sign", tree}
	if parent != nil {
		args = append(args, "-p", parent.String())
	}
	args = append(args, "-m", message)
	env := []string{
		"GIT_AUTHOR_NAME=" + authorName, "GIT_AUTHOR_EMAIL=" + authorEmail,
		"GIT_COMMITTER_NAME=" + engineName, "GIT_COMMITTER_EMAIL=" + engineEmail,
	}
	out, _, err := g.run(ctx, invocation{dir: root, env: env}, args...)
	if err != nil {
		return domain.GitHash{}, err
	}
	return domain.ParseGitHash(strings.TrimSpace(string(out)))
}

type FileCommit struct {
	Root        string
	Branch      domain.Branch
	Parent      domain.GitHash
	Path        string
	Content     string
	Message     string
	AuthorName  string
	AuthorEmail string
}

func (c FileCommit) validate() error {
	plainPath := c.Path != "" && !strings.HasPrefix(c.Path, ".") && !strings.ContainsFunc(c.Path, func(r rune) bool { return r == '/' || r == '\\' || unicode.IsControl(r) })
	switch {
	case !plainPath:
		return fmt.Errorf("gitrepo: %q is not the name of one file at the top of the repository", c.Path)
	case plain(c.Message) != c.Message || c.Message == "":
		return errors.New("gitrepo: a commit message must be one line of plain text")
	case c.AuthorName == "" || c.AuthorEmail == "" || strings.ContainsFunc(c.AuthorName+c.AuthorEmail, func(r rune) bool { return r == '<' || r == '>' || unicode.IsControl(r) }):
		return errors.New("gitrepo: the author of a commit needs a name and an email without line breaks or angle brackets")
	}
	return nil
}

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func (g *Git) CommitFile(ctx context.Context, c FileCommit) (domain.Subject, error) {
	if err := c.validate(); err != nil {
		return domain.Subject{}, err
	}
	ref := "refs/heads/" + c.Branch.String()
	blob, _, err := g.run(ctx, invocation{dir: c.Root, stdin: c.Content}, "hash-object", "-w", "--stdin")
	if err != nil {
		return domain.Subject{}, err
	}
	tree, _, err := g.run(ctx, invocation{dir: c.Root, stdin: "100644 blob " + strings.TrimSpace(string(blob)) + "\t" + c.Path + "\n"}, "mktree")
	if err != nil {
		return domain.Subject{}, err
	}
	treeID := strings.TrimSpace(string(tree))
	commit, err := g.commitTree(ctx, c.Root, &c.Parent, treeID, c.Message, c.AuthorName, c.AuthorEmail)
	if err != nil {
		return domain.Subject{}, err
	}
	if _, _, err := g.run(ctx, invocation{dir: c.Root, retryOnLock: true}, "update-ref", ref, commit.String(), c.Parent.String()); err != nil {
		return domain.Subject{}, fmt.Errorf("gitrepo: move %s from %s to the new commit: %w", ref, c.Parent, err)
	}
	return domain.ParseSubject(commit.String(), treeID)
}
