package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var pullAddressForm = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/pull/([1-9][0-9]{0,8})$`)

func ParsePullAddress(s string) (PullRef, error) {
	m := pullAddressForm.FindStringSubmatch(s)
	if m == nil {
		return PullRef{}, invalid("pull_request", "is not an address like https://github.com/owner/repository/pull/12")
	}
	number, _ := strconv.Atoi(m[3])
	return PullRef{Repo: m[1] + "/" + m[2], Number: number}, nil
}

func (r PullRef) Key() string {
	return fmt.Sprintf("https://github.com/%s/pull/%d", strings.ToLower(r.Repo), r.Number)
}

func PullKey(address string) string {
	ref, err := ParsePullAddress(address)
	if err != nil {
		return address
	}
	return ref.Key()
}

type PullTarget struct {
	address string
	branch  Branch
	root    RootID
}

func ParsePullTarget(address, branch string, root RootID) (PullTarget, error) {
	if _, err := ParsePullAddress(address); err != nil {
		return PullTarget{}, err
	}
	head, err := ParseBranch(branch)
	if err != nil {
		return PullTarget{}, err
	}
	if root == "" {
		return PullTarget{}, invalid("root", "names the repository root of the pull request")
	}
	return PullTarget{address: address, branch: head, root: root}, nil
}

func (t PullTarget) IsZero() bool { return t == PullTarget{} }

func (t PullTarget) Address() string { return t.address }

func (t PullTarget) Branch() Branch { return t.branch }

func (t PullTarget) Root() RootID { return t.root }

type PullHead struct {
	Address    string
	Repo       string
	Number     int
	Author     string
	HeadBranch string
	HeadCommit GitHash
	Open       bool
	SameRepo   bool
	ByViewer   bool
}

func (h PullHead) LivesAt(remote string) bool {
	repo, ok := GitHubRepo(remote)
	return ok && strings.EqualFold(repo, h.Repo)
}
