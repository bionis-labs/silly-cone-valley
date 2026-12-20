package folders

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	MaxEntries = 500
	MaxFound   = 50
	MaxVisited = 1000
	MaxDepth   = 4
)

var heavy = map[string]bool{"node_modules": true, "Library": true, "vendor": true, "target": true, "venv": true, "__pycache__": true, "Pods": true, "DerivedData": true}

type Entry struct {
	Name   string
	Path   string
	Git    bool
	Within string
}

type FileEntry struct {
	Name string
	Path string
	Size int64
}

type Crumb struct {
	Name string
	Path string
}

type Query struct {
	Path   string
	Text   string
	Hidden bool
	Files  bool
}

type View struct {
	Path      string
	Parent    string
	Home      string
	Crumbs    []Crumb
	Git       bool
	Branch    string
	Entries   []Entry
	More      bool
	Found     []Entry
	FoundMore bool
	Files     []FileEntry
	FilesMore bool
}

type Service struct {
	disk     Disk
	branches Branches
	home     string
}

func New(disk Disk, branches Branches, home string) *Service {
	return &Service{disk: disk, branches: branches, home: home}
}

func (s *Service) List(ctx context.Context, q Query) (View, error) {
	path, err := s.pathOf(q.Path)
	if err != nil {
		return View{}, err
	}
	names, err := s.disk.Folders(ctx, path)
	if err != nil {
		return View{}, refusal(path, err)
	}
	listed := shown(names, q.Hidden)
	view := View{Path: path, Parent: parentOf(path), Home: s.home, Crumbs: crumbsOf(path), Git: s.disk.IsRepository(ctx, path), Entries: []Entry{}, Found: []Entry{}, More: len(listed) > MaxEntries}
	if view.Git {
		view.Branch = s.branchOf(ctx, path)
	}
	for _, name := range listed[:min(len(listed), MaxEntries)] {
		child := filepath.Join(path, name)
		view.Entries = append(view.Entries, Entry{Name: name, Path: child, Git: s.disk.IsRepository(ctx, child)})
	}
	if text := strings.ToLower(strings.TrimSpace(q.Text)); text != "" {
		view.Found, view.FoundMore = s.search(ctx, path, listed, text, q.Hidden)
	}
	if q.Files {
		view.Files, view.FilesMore, err = s.filesIn(ctx, path, q)
		if err != nil {
			return View{}, err
		}
	}
	return view, nil
}

func (s *Service) filesIn(ctx context.Context, path string, q Query) ([]FileEntry, bool, error) {
	files, err := s.disk.Files(ctx, path)
	if err != nil {
		return nil, false, refusal(path, err)
	}
	text := strings.ToLower(strings.TrimSpace(q.Text))
	files = slices.DeleteFunc(slices.Clone(files), func(file File) bool {
		return !q.Hidden && strings.HasPrefix(file.Name, ".") || !strings.Contains(strings.ToLower(file.Name), text)
	})
	slices.SortFunc(files, func(a, b File) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Name, b.Name))
	})
	out := make([]FileEntry, 0, min(len(files), MaxEntries))
	for _, file := range files[:min(len(files), MaxEntries)] {
		out = append(out, FileEntry{Name: file.Name, Path: filepath.Join(path, file.Name), Size: file.Size})
	}
	return out, len(files) > MaxEntries, nil
}

func (s *Service) pathOf(raw string) (string, error) {
	if raw == "" {
		raw = s.home
	}
	if !filepath.IsAbs(raw) {
		return "", fmt.Errorf("%w: Enter a full path that starts at the top of the disk, such as %s.", domain.ErrInvalid, cmp.Or(s.home, "/Users/you"))
	}
	return filepath.Clean(raw), nil
}

type place struct {
	path  string
	depth int
}

func (s *Service) search(ctx context.Context, top string, children []string, text string, hidden bool) ([]Entry, bool) {
	found := []Entry{}
	queue := []place{}
	for _, name := range children {
		if !heavy[name] {
			queue = append(queue, place{path: filepath.Join(top, name), depth: 1})
		}
	}
	cut := len(queue) > MaxVisited
	queue = queue[:min(len(queue), MaxVisited)]
	for visited := 0; len(queue) > 0; visited++ {
		if ctx.Err() != nil {
			return found, true
		}
		next := queue[0]
		queue = queue[1:]
		names, err := s.disk.Folders(ctx, next.path)
		if err != nil {
			continue
		}
		for _, name := range shown(names, hidden) {
			child := filepath.Join(next.path, name)
			if strings.Contains(strings.ToLower(name), text) {
				if len(found) == MaxFound {
					return found, true
				}
				within, _ := filepath.Rel(top, next.path)
				found = append(found, Entry{Name: name, Path: child, Git: s.disk.IsRepository(ctx, child), Within: within})
			}
			if next.depth+1 >= MaxDepth || heavy[name] {
				continue
			}
			if visited+1+len(queue) >= MaxVisited {
				cut = true
				continue
			}
			queue = append(queue, place{path: child, depth: next.depth + 1})
		}
	}
	return found, cut
}

func (s *Service) branchOf(ctx context.Context, path string) string {
	if s.branches == nil {
		return ""
	}
	name, err := s.branches.CurrentBranch(ctx, path)
	if err != nil {
		return ""
	}
	branch, err := domain.ParseBranch(name)
	if err != nil {
		return ""
	}
	return branch.String()
}

func shown(names []string, hidden bool) []string {
	kept := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name == ".git" || !hidden && strings.HasPrefix(name, ".") })
	slices.SortFunc(kept, func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})
	return kept
}

func parentOf(path string) string {
	if parent := filepath.Dir(path); parent != path {
		return parent
	}
	return ""
}

func crumbsOf(path string) []Crumb {
	var crumbs []Crumb
	for {
		parent := filepath.Dir(path)
		if parent == path {
			crumbs = append(crumbs, Crumb{Name: path, Path: path})
			break
		}
		crumbs = append(crumbs, Crumb{Name: filepath.Base(path), Path: path})
		path = parent
	}
	slices.Reverse(crumbs)
	return crumbs
}

func refusal(path string, err error) error {
	switch {
	case errors.Is(err, ErrNoFolder):
		return fmt.Errorf("%w: There is no folder at %s. Check the path and try again.", domain.ErrInvalid, path)
	case errors.Is(err, ErrNotFolder):
		return fmt.Errorf("%w: %s is a file, not a folder. Choose the folder it is in.", domain.ErrInvalid, path)
	case errors.Is(err, ErrNoAccess):
		return fmt.Errorf("%w: %s cannot be opened: your computer does not let the app list it.", domain.ErrInvalid, path)
	}
	return fmt.Errorf("folders: list %s: %w", path, err)
}
