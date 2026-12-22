package city

import (
	"context"
	"log/slog"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	MaxFiles   = 4000
	ChurnDays  = 90
	ScanBudget = 25 * time.Second
)

var heavy = map[string]bool{"node_modules": true, "vendor": true, "target": true, "venv": true, "__pycache__": true, "Pods": true, "DerivedData": true, "dist": true, "build": true}

func SkipFolder(name string) bool { return strings.HasPrefix(name, ".") || heavy[name] }

func Skipped(file string) bool {
	for part := range strings.SplitSeq(path.Dir(file), "/") {
		if part != "." && SkipFolder(part) {
			return true
		}
	}
	return false
}

type File struct {
	Path  string
	Size  int64
	Churn int
}

type Scan struct {
	Files     []File
	Truncated bool
}

type Change struct {
	Path string
	Kind domain.ChangeKind
	Size int64
}

type Repositories interface {
	Tracked(ctx context.Context, root string, since time.Duration, limit int) (Scan, error)
	Uncommitted(ctx context.Context, dir string, base domain.GitHash) ([]Change, error)
	Committed(ctx context.Context, root string, base, head domain.GitHash) ([]Change, error)
	HeadOf(ctx context.Context, root string) (domain.GitHash, error)
	Within(ctx context.Context, root string) (string, error)
}

type Folders interface {
	Walk(ctx context.Context, root string, since time.Duration, limit int) (Scan, error)
	Read(ctx context.Context, root, file string, limit int) (FileData, error)
}

type Projects interface {
	GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error)
}

type Clock func() time.Time

type Root struct {
	ID        domain.RootID
	Kind      domain.RootKind
	Path      string
	Branch    string
	Files     []File
	Truncated bool
	Failed    string
}

type City struct {
	Project   domain.ProjectID
	Name      string
	Days      int
	Roots     []Root
	ScannedAt time.Time
}

type Service struct {
	projects     Projects
	repositories Repositories
	folders      Folders
	now          Clock

	board      Board
	folderWork FolderWork
	mu         sync.Mutex
	answers    map[answerKey][]Change
	log        *slog.Logger
	warned     map[reading]bool
}

func New(projects Projects, repositories Repositories, folders Folders, now Clock) *Service {
	return &Service{projects: projects, repositories: repositories, folders: folders, now: now, answers: map[answerKey][]Change{}, log: slog.New(slog.DiscardHandler), warned: map[reading]bool{}}
}

func (s *Service) Of(ctx context.Context, id domain.ProjectID) (City, error) {
	project, err := s.projects.GetProject(ctx, id)
	if err != nil {
		return City{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, ScanBudget)
	defer cancel()
	city := City{Project: id, Name: project.Name().String(), Days: ChurnDays, Roots: []Root{}, ScannedAt: s.now()}
	since := ChurnDays * 24 * time.Hour
	for _, root := range project.Roots() {
		out := Root{ID: root.ID(), Kind: root.Kind(), Path: root.Repository().String(), Branch: root.Branch().String(), Files: []File{}}
		var scan Scan
		var err error
		if root.IsFolder() {
			scan, err = s.folders.Walk(ctx, out.Path, since, MaxFiles)
		} else {
			scan, err = s.repositories.Tracked(ctx, out.Path, since, MaxFiles)
		}
		if err != nil {
			out.Failed = "This root could not be read."
		}
		for _, file := range scan.Files {
			if !Skipped(file.Path) && len(out.Files) < MaxFiles {
				out.Files = append(out.Files, file)
			}
		}
		out.Truncated = scan.Truncated
		city.Roots = append(city.Roots, out)
	}
	return city, nil
}
