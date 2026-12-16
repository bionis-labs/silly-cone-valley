package domain

import "strings"

type GitHash struct{ hex string }

func ParseGitHash(s string) (GitHash, error) {
	if len(s) != 40 && len(s) != 64 || strings.Trim(s, "0123456789abcdef") != "" {
		return GitHash{}, invalid("git_hash", "must be 40 or 64 lowercase hexadecimal characters")
	}
	return GitHash{hex: s}, nil
}

func (h GitHash) String() string { return h.hex }

type Subject struct {
	commit GitHash
	tree   GitHash
}

func ParseSubject(commit, tree string) (Subject, error) {
	c, err := ParseGitHash(commit)
	if err != nil {
		return Subject{}, err
	}
	t, err := ParseGitHash(tree)
	if err != nil {
		return Subject{}, err
	}
	return Subject{commit: c, tree: t}, nil
}

func (s Subject) Commit() GitHash { return s.commit }

func (s Subject) Tree() GitHash { return s.tree }
