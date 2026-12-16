package domain

import (
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	maxBranchLength = 200
	branchPrefix    = "scv/"
)

type ProjectID string

func ParseProjectID(s string) (ProjectID, error) {
	id, err := parseUUID("project_id", s)
	return ProjectID(id), err
}

func (id ProjectID) String() string { return string(id) }

type Repository struct{ path string }

func ParseRepository(s string) (Repository, error) {
	if !filepath.IsAbs(s) || filepath.Clean(s) != s {
		return Repository{}, invalid("repository", "must be a clean absolute path")
	}
	return Repository{path: s}, nil
}

func (r Repository) String() string { return r.path }

type Branch struct{ name string }

func ParseBranch(s string) (Branch, error) {
	bad := s == "" || len(s) > maxBranchLength ||
		strings.HasPrefix(s, "-") || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") || strings.HasSuffix(s, ".") || strings.HasSuffix(s, ".lock") ||
		strings.Contains(s, "..") || strings.Contains(s, "//") || strings.Contains(s, "@{") || s == "@" ||
		strings.ContainsFunc(s, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("~^:?*[\\", r)
		})
	if bad {
		return Branch{}, invalid("branch", "is not a usable git branch name")
	}
	for segment := range strings.SplitSeq(s, "/") {
		if strings.HasPrefix(segment, ".") || strings.HasSuffix(segment, ".lock") {
			return Branch{}, invalid("branch", "is not a usable git branch name")
		}
	}
	return Branch{name: s}, nil
}

func (b Branch) String() string { return b.name }

type Project struct {
	id    ProjectID
	name  Name
	roots []Root
	auto  AutoApprovalSettings
}

func AddProject(id ProjectID, name Name, home Root, at time.Time) (Project, []Event) {
	p := Project{id: id, name: name, roots: []Root{home}, auto: DefaultAutoApproval()}
	return p, []Event{ProjectAdded{ProjectID: id, Name: name, Root: home.id, Kind: home.kind, Repository: home.repository.String(), BaseBranch: home.branch.String(), At: at}}
}

func (p Project) ID() ProjectID { return p.id }

func (p Project) Name() Name { return p.name }

func (p Project) AutoApproval() AutoApprovalSettings { return p.auto }

func (p Project) SetAutoApproval(settings AutoApprovalSettings, at time.Time) (Project, []Event) {
	if p.auto.Same(settings) {
		return p, nil
	}
	p.auto = settings
	return p, []Event{ProjectAutoApprovalSet{ProjectID: p.id, Settings: settings.Input(), At: at}}
}
