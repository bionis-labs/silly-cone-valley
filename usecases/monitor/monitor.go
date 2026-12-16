package monitor

import (
	"context"
	"regexp"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	MaxFiles = 4
	MaxLines = 200
	MaxLine  = 160
)

type Tasks interface {
	Board(ctx context.Context) (task.Snapshot, error)
}

type Diffs interface {
	WorkingDiff(ctx context.Context, folder string, base domain.GitHash) (string, error)
}

type LineKind string

const (
	Added   LineKind = "add"
	Removed LineKind = "remove"
	Context LineKind = "context"
	Hunk    LineKind = "hunk"
)

type Line struct {
	Kind LineKind
	Text string
}

type File struct {
	Path    string
	Added   int
	Removed int
	Lines   []Line
}

type Root struct {
	Root   domain.RootID
	Branch string
	Files  []File
}

type View struct {
	Task  domain.TaskID
	Roots []Root
	More  bool
}

type Service struct {
	tasks Tasks
	diffs Diffs
}

func New(tasks Tasks, diffs Diffs) *Service { return &Service{tasks: tasks, diffs: diffs} }

func (s *Service) Read(ctx context.Context, persona domain.PersonaID) (View, error) {
	board, err := s.tasks.Board(ctx)
	if err != nil {
		return View{}, err
	}
	var working domain.Task
	for _, t := range board.Tasks {
		if t.State() == domain.TaskStateActive && t.Persona() == persona {
			working = t
			break
		}
	}
	if working.ID() == "" {
		return View{}, nil
	}
	view := View{Task: working.ID()}
	for _, p := range board.Projects {
		if p.ID() != working.ProjectID() {
			continue
		}
		budget := MaxLines
		for _, root := range p.RootsFor(working.Kind()) {
			base := working.Pin().Base(root.ID())
			if root.IsFolder() || base == (domain.GitHash{}) || budget == 0 {
				continue
			}
			raw, err := s.diffs.WorkingDiff(ctx, root.Repository().TaskWorktree(working.ID()), base)
			if err != nil {
				return View{}, err
			}
			files, more := Parse(raw, budget)
			view.More = view.More || more
			for _, f := range files {
				budget -= len(f.Lines)
			}
			if len(files) > 0 {
				view.Roots = append(view.Roots, Root{Root: root.ID(), Branch: root.Branch().String(), Files: files})
			}
		}
	}
	return view, nil
}

var secretPart = regexp.MustCompile(`(?i)^(\.env.*|\.netrc|\.npmrc|\.pypirc|\.pgpass|\.git-credentials|\.ssh|\.aws|\.gnupg|\.kube|\.docker|id_(rsa|dsa|ecdsa|ed25519).*|.*\.(pem|key|p12|pfx|keystore|jks|kdbx|gpg|asc|ppk|p8|keychain|keychain-db)|service-account.*\.json|.*(secret|token|credential|passwd|password|apikey|api[-_]key|private[-_]?key).*)$`)

func SecretLooking(path string) bool {
	for part := range strings.SplitSeq(path, "/") {
		clean := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2060 && r <= 0x2069) || r == 0xfeff {
				return -1
			}
			return r
		}, part)), " ")
		if secretPart.MatchString(clean) {
			return true
		}
	}
	return false
}

func Parse(raw string, budget int) (files []File, more bool) {
	var cur *File
	var skip, binary, inHunk bool
	var oldPath string
	flush := func() {
		if cur != nil && !binary && !skip && cur.Path != "" {
			files = append(files, *cur)
		}
		cur, skip, binary, inHunk, oldPath = nil, false, false, false, ""
	}
	for line := range strings.Lines(raw) {
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			cur = &File{}
		case cur == nil:
		case strings.HasPrefix(line, "Binary files "), strings.HasPrefix(line, "GIT binary patch"):
			binary = true
		case !inHunk && strings.HasPrefix(line, "--- "):
			oldPath = pathOf(line[4:])
		case !inHunk && strings.HasPrefix(line, "+++ "):
			cur.Path = cmpPath(pathOf(line[4:]), oldPath)
			skip = SecretLooking(cur.Path)
		case strings.HasPrefix(line, "@@"):
			inHunk = true
			if !skip {
				cur.Lines = append(cur.Lines, Line{Kind: Hunk, Text: cut(hunkLabel(line))})
			}
		case !inHunk || skip:
		case strings.HasPrefix(line, "+"):
			cur.Added++
			cur.Lines = append(cur.Lines, Line{Kind: Added, Text: cut(line[1:])})
		case strings.HasPrefix(line, "-"):
			cur.Removed++
			cur.Lines = append(cur.Lines, Line{Kind: Removed, Text: cut(line[1:])})
		case strings.HasPrefix(line, " "):
			cur.Lines = append(cur.Lines, Line{Kind: Context, Text: cut(line[1:])})
		}
	}
	flush()
	return limit(files, budget)
}

func limit(files []File, budget int) ([]File, bool) {
	more := len(files) > MaxFiles
	files = files[:min(len(files), MaxFiles)]
	for i := range files {
		if len(files[i].Lines) > budget {
			files[i].Lines = files[i].Lines[:budget]
			more = true
		}
		budget -= len(files[i].Lines)
	}
	return files, more
}

func pathOf(field string) string {
	field, _, _ = strings.Cut(field, "\t")
	field = strings.Trim(field, `"`)
	if field == "/dev/null" {
		return ""
	}
	if len(field) > 2 && (field[:2] == "a/" || field[:2] == "b/") {
		return field[2:]
	}
	return field
}

func cmpPath(now, before string) string {
	if now != "" {
		return now
	}
	return before
}

func hunkLabel(line string) string {
	_, rest, ok := strings.Cut(line[2:], "@@")
	if !ok {
		return ""
	}
	return strings.TrimSpace(rest)
}

func cut(text string) string {
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\t", "  "), "�")
	runes := []rune(text)
	if len(runes) <= MaxLine {
		return text
	}
	return string(runes[:MaxLine])
}
