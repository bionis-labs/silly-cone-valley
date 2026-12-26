package domain

import (
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func RemoteKey(remote string) string {
	r := strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(remote), "/"), ".git")
	if u, err := url.Parse(r); err == nil && u.Scheme != "" && u.Host != "" {
		return strings.ToLower(u.Hostname()) + "/" + strings.Trim(u.Path, "/")
	}
	if host, path, ok := strings.Cut(r, ":"); ok && !strings.ContainsAny(host, `/\`) && len(host) > 1 {
		if _, after, found := strings.Cut(host, "@"); found {
			host = after
		}
		return strings.ToLower(host) + "/" + strings.Trim(path, "/")
	}
	return r
}

const maxRootIDLength = 40

type RootID string

func ParseRootID(s string) (RootID, error) {
	if s == "" || len(s) > maxRootIDLength || strings.ContainsFunc(s, func(r rune) bool { return !rootIDRune(r) }) || s[0] == '-' || s[len(s)-1] == '-' {
		return "", invalid("root", "must be 1 to 40 lower-case letters, digits and inner hyphens")
	}
	return RootID(s), nil
}

func rootIDRune(r rune) bool { return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' }

func RootIDOf(r Repository) RootID {
	var b strings.Builder
	for _, c := range strings.ToLower(filepath.Base(r.path)) {
		switch {
		case rootIDRune(c) && c != '-':
			b.WriteRune(c)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	id := strings.TrimRight(b.String()[:min(b.Len(), maxRootIDLength)], "-")
	if id == "" {
		return "root"
	}
	return RootID(id)
}

func (id RootID) String() string { return string(id) }

type RootKind string

const (
	RootRepository RootKind = "repository"
	RootFolder     RootKind = "folder"
)

func ParseRootKind(s string) (RootKind, error) {
	switch kind := RootKind(s); kind {
	case RootRepository, RootFolder:
		return kind, nil
	}
	return "", invalid("kind", "must be repository or folder")
}

type Root struct {
	id         RootID
	kind       RootKind
	repository Repository
	branch     Branch
}

func NewRepositoryRoot(id RootID, repository Repository, branch Branch) Root {
	return Root{id: id, kind: RootRepository, repository: repository, branch: branch}
}

func NewFolderRoot(id RootID, folder Repository) Root {
	return Root{id: id, kind: RootFolder, repository: folder}
}

func (r Root) ID() RootID { return r.id }

func (r Root) IsFolder() bool { return r.kind == RootFolder }

func (r Root) Kind() RootKind { return r.kind }

func (r Root) Repository() Repository { return r.repository }

func (r Root) Branch() Branch { return r.branch }

type RootSnapshot struct {
	ID         RootID
	Kind       RootKind
	Repository Repository
	Branch     Branch
}

func (r Root) Snapshot() RootSnapshot {
	return RootSnapshot{ID: r.id, Kind: r.kind, Repository: r.repository, Branch: r.branch}
}

func RestoreRoot(s RootSnapshot) Root {
	return Root{id: s.ID, kind: s.Kind, repository: s.Repository, branch: s.Branch}
}

func OutsideTheEngine(r Repository, engineRoot string) error {
	if engineRoot != "" && nested(r.path, engineRoot) {
		return invalid("repository", "is the app's own folder, holds it or is inside it")
	}
	return nil
}

func Nested(a, b Repository) bool { return nested(a.path, b.path) }

func Holds(outer, inner Repository) bool { return outer == inner || within(inner.path, outer.path) }

func nested(a, b string) bool { return a == b || within(a, b) || within(b, a) }

func within(child, parent string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (p Project) Home() Root {
	if len(p.roots) == 0 {
		return Root{}
	}
	return p.roots[0]
}

func (p Project) Roots() []Root { return slices.Clone(p.roots) }

func (p Project) Root(id RootID) (Root, bool) {
	i := p.rootIndex(id)
	if i < 0 {
		return Root{}, false
	}
	return p.roots[i], true
}

func (p Project) rootIndex(id RootID) int {
	return slices.IndexFunc(p.roots, func(r Root) bool { return r.id == id })
}

func (p Project) knownRoot(id RootID) (int, error) {
	i := p.rootIndex(id)
	if i < 0 {
		return i, invalid("root", fmt.Sprintf("%s is not a root of this project", id))
	}
	return i, nil
}

func (p Project) AddRoot(r Root, at time.Time) (Project, []Event, error) {
	if r.id == "" {
		return p, nil, invalid("root", "is empty")
	}
	for _, other := range p.roots {
		if other.id == r.id {
			return p, nil, conflict(fmt.Sprintf("the project already has a root named %s. Give this one another name.", r.id))
		}
		if other.repository == r.repository {
			return p, nil, conflict(fmt.Sprintf("this folder is already the root %s of this project", other.id))
		}
		if (other.IsFolder() || r.IsFolder()) && Nested(other.repository, r.repository) {
			return p, nil, conflict(fmt.Sprintf("this folder is inside or above the root %s, and tasks change the files of a folder root in place. Only git repositories may sit inside each other in one project.", other.id))
		}
	}
	p.roots = append(slices.Clone(p.roots), r)
	return p, []Event{ProjectRootAdded{ProjectID: p.id, Root: r.id, Kind: r.kind, Repository: r.repository.String(), Branch: r.branch.String(), At: at}}, nil
}

func (p Project) RemoveRoot(id RootID, at time.Time) (Project, []Event, error) {
	i, err := p.knownRoot(id)
	if err != nil {
		return p, nil, err
	}
	if i == 0 {
		return p, nil, conflict(fmt.Sprintf("%s is the home root, where every run of the project starts, so it stays. Add a new project to start from another folder.", id))
	}
	p.roots = slices.Delete(slices.Clone(p.roots), i, i+1)
	return p, []Event{ProjectRootRemoved{ProjectID: p.id, Root: id, At: at}}, nil
}

func (p Project) ChangeRoot(id RootID, branch Branch, at time.Time) (Project, []Event, error) {
	i, err := p.knownRoot(id)
	if err != nil || p.roots[i].branch == branch {
		return p, nil, err
	}
	if p.roots[i].IsFolder() {
		return p, nil, conflict(fmt.Sprintf("the root %s is a folder, so it has no branch to change", id))
	}
	p.roots = slices.Clone(p.roots)
	p.roots[i].branch = branch
	return p, []Event{ProjectRootChanged{ProjectID: p.id, Root: id, Branch: branch.String(), At: at}}, nil
}

func (p Project) WithRootsOf(other Project) Project {
	p.roots = slices.Clone(other.roots)
	return p
}

func (p Project) RootsFor(kind TaskKind) []Root {
	if kind == KindResearch {
		return p.roots[:min(len(p.roots), 1)]
	}
	return p.Roots()
}

func TasksAtRest(tasks []Task, what string) error {
	started := 0
	for _, t := range tasks {
		if !t.Pin().IsZero() && t.State() != TaskStateDone && t.State() != TaskStateCancelled {
			started++
		}
	}
	if started > 0 {
		return conflict(fmt.Sprintf("%d tasks of this project started under the current %s. Let them finish or cancel them, then change the %s.", started, what, what))
	}
	return nil
}

func RootsAtRest(tasks []Task, goals []Goal) error {
	if err := TasksAtRest(tasks, "roots"); err != nil {
		return err
	}
	open := 0
	for _, g := range goals {
		if !g.State().Terminal() {
			open++
		}
	}
	if open > 0 {
		return conflict(fmt.Sprintf("%d goals of this project are open, and each one started from the current roots. Let them ship or cancel them, then change the roots.", open))
	}
	return nil
}
