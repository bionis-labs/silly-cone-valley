package workspacefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

// shortcut: the root CLAUDE.md, CLAUDE.local.md and their relative @imports (3 deep, 100 at most) share 256 KiB, and CLAUDE.md files in subfolders are not read; raise the caps or read subfolders when a project needs it.
const (
	maxGuidanceBytes = 256 << 10
	maxImportDepth   = 3
	maxImports       = 100
	maxLeftOutNamed  = 10
	noRoomLeft       = "there was no room left for it, so read the file for it"
	notRelative      = "the app follows only an import relative to the file"
	outsideFolder    = "it is outside the folder"
	tooDeep          = "it is imported more than 3 deep"
	tooMany          = "the app follows at most 100 imports"
	unreadable       = "it could not be read inside the folder"
)

var (
	guidanceFiles = []string{"CLAUDE.md", "CLAUDE.local.md"}
	importPattern = regexp.MustCompile(`(?:^|\s)@((?:[^\s\\]|\\ )+)`)
)

func (w *Workspaces) Guidance(ctx context.Context, dir string) ([]domain.GuidanceFile, error) {
	return readGuidance(ctx, dir, maxGuidanceBytes)
}

type guidanceReader struct {
	ctx     context.Context
	root    *os.Root
	budget  int
	imports int
	leftOut int
	seen    map[string]bool
	files   []domain.GuidanceFile
}

func readGuidance(ctx context.Context, dir string, budget int) ([]domain.GuidanceFile, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	r := &guidanceReader{ctx: ctx, root: root, budget: budget, seen: map[string]bool{}}
	for _, name := range guidanceFiles {
		if err := r.read(name, 0); err != nil {
			return r.files, err
		}
	}
	if more := r.leftOut - maxLeftOutNamed; more > 0 {
		r.files = append(r.files, domain.GuidanceFile{Name: fmt.Sprintf("%d more", more), LeftOut: "for the same reasons"})
	}
	return r.files, nil
}

func (r *guidanceReader) read(name string, depth int) error {
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if r.seen[name] {
		return nil
	}
	r.seen[name] = true
	text, cut, err := readBounded(r.root, name, r.budget)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil && depth == 0:
		return err
	case err != nil:
		r.leave(name, unreadable)
		return nil
	case text == "" && cut:
		r.leave(name, noRoomLeft)
		return nil
	case text == "":
		return nil
	}
	r.budget -= len(text)
	r.files = append(r.files, domain.GuidanceFile{Name: name, Text: text, Cut: cut})
	for _, written := range importsOf(text) {
		target, problem := importTarget(name, written)
		switch {
		case problem != "":
			r.leave(written, problem)
		case r.seen[target]:
		case depth == maxImportDepth:
			r.leave(target, tooDeep)
		case r.imports == maxImports:
			r.leave(target, tooMany)
		default:
			r.imports++
			if err := r.read(target, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *guidanceReader) leave(name, reason string) {
	if r.leftOut++; r.leftOut <= maxLeftOutNamed {
		r.files = append(r.files, domain.GuidanceFile{Name: name, LeftOut: reason})
	}
}

func importTarget(importer, written string) (string, string) {
	if strings.HasPrefix(written, "/") || strings.HasPrefix(written, "~") {
		return "", notRelative
	}
	target := path.Join(path.Dir(importer), written)
	if target == ".." || strings.HasPrefix(target, "../") {
		return "", outsideFolder
	}
	return target, ""
}

func importsOf(text string) []string {
	var found []string
	fenced := false
	for line := range strings.Lines(text) {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		for _, m := range importPattern.FindAllStringSubmatch(outsideCodeSpans(line), -1) {
			found = append(found, strings.ReplaceAll(m[1], `\ `, " "))
		}
	}
	return found
}

func outsideCodeSpans(line string) string {
	parts := strings.Split(line, "`")
	for i := 1; i < len(parts); i += 2 {
		parts[i] = " "
	}
	return strings.Join(parts, " ")
}

func readBounded(root *os.Root, name string, budget int) (string, bool, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|nonBlocking, 0)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, fs.ErrNotExist
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(budget)+1))
	if err != nil {
		return "", false, err
	}
	if len(data) <= budget {
		return string(data), false, nil
	}
	data = data[:budget]
	for range utf8.UTFMax - 1 {
		if r, size := utf8.DecodeLastRune(data); r != utf8.RuneError || size != 1 {
			break
		}
		data = data[:len(data)-1]
	}
	return string(data), true, nil
}
