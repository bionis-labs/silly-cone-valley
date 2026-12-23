package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const MaxCatalogueDescription = 300

type SkillRef struct {
	name   SkillID
	source string
	path   string
	commit string
}

func ParseSkillRef(name, source, path, commit string) (SkillRef, error) {
	id, err := ParseSkillID(name)
	if err != nil {
		return SkillRef{}, err
	}
	if !validRepository(source) {
		return SkillRef{}, invalid("source", "must be a repository like owner/repo")
	}
	if !validRefPath(path) {
		return SkillRef{}, invalid("path", "must be a folder inside the repository, or . for its top")
	}
	if !ValidCommit(commit) {
		return SkillRef{}, invalid("commit", "must be 40 lower-case hex characters")
	}
	return SkillRef{name: id, source: source, path: path, commit: commit}, nil
}

func (r SkillRef) Name() SkillID  { return r.name }
func (r SkillRef) Source() string { return r.source }
func (r SkillRef) Path() string   { return r.path }
func (r SkillRef) Commit() string { return r.commit }

func validRepository(s string) bool {
	owner, repo, ok := strings.Cut(s, "/")
	return ok && validRepositoryPart(owner) && validRepositoryPart(repo)
}

func validRepositoryPart(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' && r != '.'
	})
}

func validRefPath(p string) bool {
	if p == "." {
		return true
	}
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || !utf8.ValidString(p) {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsFunc(part, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return false
		}
	}
	return true
}

func ValidCommit(s string) bool {
	return len(s) == CommitLength && !strings.ContainsFunc(s, func(r rune) bool { return (r < '0' || r > '9') && (r < 'a' || r > 'f') })
}

type CatalogueSkill struct {
	Ref         SkillRef
	UserRun     bool
	Description string
	Roles       []SkillRecommendation
}

func NewCatalogueSkill(ref SkillRef, userRun bool, description string) (CatalogueSkill, error) {
	if description == "" || utf8.RuneCountInString(description) > MaxCatalogueDescription {
		return CatalogueSkill{}, invalid("description", fmt.Sprintf("must be 1 to %d characters", MaxCatalogueDescription))
	}
	return CatalogueSkill{Ref: ref, UserRun: userRun, Description: description, Roles: SkillRecommendations(ref.Name())}, nil
}

const (
	SkillArchiveHost = "codeload.github.com"
	SkillRefsHost    = "github.com"
	CommitLength     = 40
	DefaultSkillRef  = "HEAD"
	maxSkillRefBytes = 200
)

var SkillRefsHosts = []string{SkillRefsHost}

var SkillArchiveHosts = []string{SkillArchiveHost, "github.com", "raw.githubusercontent.com"}

type GithubSkill struct {
	source string
	path   string
	ref    string
}

func ParseGithubSkill(source, path, ref string) (GithubSkill, error) {
	if !validRepository(source) {
		return GithubSkill{}, invalid("source", "must be a repository like owner/repo")
	}
	if path != "" && !validRefPath(path) {
		return GithubSkill{}, invalid("path", "must be a folder inside the repository, or . for its top")
	}
	if ref == "" {
		ref = DefaultSkillRef
	}
	if !validGitRef(ref) {
		return GithubSkill{}, invalid("ref", "must be a branch, tag or commit name of letters, digits, . - _ and /")
	}
	return GithubSkill{source: source, path: path, ref: ref}, nil
}

func (g GithubSkill) Source() string { return g.source }
func (g GithubSkill) Path() string   { return g.path }
func (g GithubSkill) Ref() string    { return g.ref }

func (g GithubSkill) ArchiveAddress() (WebAddress, error) {
	return ParseWebAddress("https://" + SkillArchiveHost + "/" + g.source + "/tar.gz/" + g.ref)
}

func (g GithubSkill) RefsAddress() (WebAddress, error) {
	return ParseWebAddress("https://" + SkillRefsHost + "/" + g.source + ".git/info/refs?service=git-upload-pack")
}

func (g GithubSkill) PinnedCommit() bool { return ValidCommit(g.ref) }

func validGitRef(ref string) bool {
	if len(ref) > maxSkillRefBytes || strings.HasPrefix(ref, "-") || strings.HasPrefix(ref, "/") || strings.HasSuffix(ref, "/") || strings.HasSuffix(ref, ".") || strings.Contains(ref, "..") || strings.Contains(ref, "//") {
		return false
	}
	return !strings.ContainsFunc(ref, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' && r != '.' && r != '/'
	})
}
