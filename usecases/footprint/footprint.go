package footprint

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type Stat struct {
	Exists    bool
	Bytes     int64
	LastWrite time.Time
}

type Disk interface {
	Inspect(ctx context.Context, path string) (Stat, error)
}

type Runs interface {
	Runs(ctx context.Context) (run.RunsSnapshot, error)
}

type Settings struct {
	Home    string
	AppRoot string
	OS      string

	PhoneKeys string
}

type Checked struct {
	Title     string
	Base      string
	Reason    string
	Supported bool
	Expected  int
	Found     int
	Bytes     int64
	LastWrite time.Time
}

type Unchecked struct {
	Path   string
	Reason string
}

type AppFolder struct {
	Path      string
	Bytes     int64
	LastWrite time.Time
}

type View struct {
	App       AppFolder
	Checked   []Checked
	Unchecked []Unchecked
}

type Service struct {
	runs     Runs
	disk     Disk
	settings Settings
}

func New(runs Runs, disk Disk, settings Settings) *Service {
	return &Service{runs: runs, disk: disk, settings: settings}
}

const longestFolderName = 200

func FolderName(workspace string) string {
	var b strings.Builder
	for _, r := range workspace {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r > 0xFFFF:
			b.WriteString("--")
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

func folderPattern(workspace string) string {
	name := FolderName(workspace)
	if len(name) <= longestFolderName {
		return name
	}
	return name[:longestFolderName] + "-*"
}

func (s *Service) View(ctx context.Context) (View, error) {
	snap, err := s.runs.Runs(ctx)
	if err != nil {
		return View{}, err
	}
	var folders, opening []string
	for _, r := range snap.Runs {
		folders = append(folders, folderPattern(r.Workspace().String()))
		if r.OpensSession() {
			opening = append(opening, folderPattern(r.Workspace().String()))
		}
	}
	folders, opening = distinct(folders), distinct(opening)
	app, err := s.disk.Inspect(ctx, s.settings.AppRoot)
	if err != nil {
		return View{}, err
	}
	view := View{App: AppFolder{Path: s.settings.AppRoot, Bytes: app.Bytes, LastWrite: app.LastWrite}, Unchecked: s.unchecked()}
	for _, spot := range s.spots() {
		checked, err := s.check(ctx, spot, foldersFor(spot, folders, opening))
		if err != nil {
			return View{}, err
		}
		view.Checked = append(view.Checked, checked)
	}
	return view, nil
}

func distinct(folders []string) []string {
	slices.Sort(folders)
	return slices.Compact(folders)
}

type spot struct {
	title, reason, base string
	supported           bool
	sessionsOnly        bool
}

func foldersFor(sp spot, all, opening []string) []string {
	if sp.sessionsOnly {
		return opening
	}
	return all
}

func (s *Service) spots() []spot {
	cache := spot{title: "Claude cache", reason: "The claude CLI keeps a cache folder named after each run's folder."}
	if s.settings.OS == "darwin" {
		cache.base, cache.supported = filepath.Join(s.settings.Home, "Library", "Caches", "claude-cli-nodejs"), true
	}
	return []spot{
		{
			title: "Claude transcripts", base: filepath.Join(s.settings.Home, ".claude", "projects"), supported: true, sessionsOnly: true,
			reason: "The claude CLI saves a persona's conversation in a folder named after the folder of the run that opened it.",
		},
		cache,
	}
}

func (s *Service) check(ctx context.Context, sp spot, folders []string) (Checked, error) {
	out := Checked{Title: sp.title, Base: sp.base, Reason: sp.reason, Supported: sp.supported, Expected: len(folders)}
	if !sp.supported {
		return out, nil
	}
	for _, folder := range folders {
		stat, err := s.disk.Inspect(ctx, filepath.Join(sp.base, folder))
		if err != nil {
			return Checked{}, err
		}
		if !stat.Exists {
			continue
		}
		out.Found++
		out.Bytes += stat.Bytes
		if stat.LastWrite.After(out.LastWrite) {
			out.LastWrite = stat.LastWrite
		}
	}
	return out, nil
}

func (s *Service) unchecked() []Unchecked {
	home := s.settings.Home
	list := []Unchecked{
		{Path: filepath.Join(home, ".claude.json"), Reason: "The claude CLI's account and settings state. Your other Claude sessions change it all day, so comparing it would prove nothing."},
		{Path: filepath.Join(home, ".claude") + string(filepath.Separator), Reason: "Everything in the Claude folder except the transcripts above: settings, history and sessions shared with your other Claude sessions."},
	}
	if s.settings.PhoneKeys != "" {
		list = append(list, Unchecked{Path: s.settings.PhoneKeys, Reason: "The app adds one line here when you authorize a phone's key, and only then. Your other programs and your own edits change this file too, so comparing it would prove nothing."})
	}
	if s.settings.OS == "darwin" {
		list = append(list, Unchecked{Path: "Keychain item Claude Code-credentials", Reason: "Your Claude login. The claude CLI reads it; this app never does."})
	}
	return list
}
