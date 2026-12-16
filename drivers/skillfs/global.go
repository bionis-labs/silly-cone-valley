package skillfs

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

const maxGlobalNames = 1000

type Global struct {
	home string
}

func NewGlobal(home string) *Global { return &Global{home: home} }

func (g *Global) listing() string { return filepath.Join(g.home, ".claude", "skills") }

func (g *Global) places() []string {
	var out []string
	for _, dir := range []string{g.listing(), filepath.Join(g.home, ".agents", "skills")} {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			out = append(out, real)
		}
	}
	return out
}

func (g *Global) Names(ctx context.Context) ([]skills.GlobalName, error) {
	if g.home == "" {
		return []skills.GlobalName{}, nil
	}
	entries, err := os.ReadDir(g.listing())
	if err != nil {
		if os.IsNotExist(err) {
			return []skills.GlobalName{}, nil
		}
		return nil, fmt.Errorf("skillfs: list %s: %w", g.listing(), err)
	}
	places := g.places()
	out := make([]skills.GlobalName, 0, len(entries))
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || entry.Type().IsRegular() {
			continue
		}
		if len(out) == maxGlobalNames {
			break
		}
		_, problem := g.resolve(name, places)
		out = append(out, skills.GlobalName{Name: name, Damaged: problem})
	}
	return out, nil
}

func (g *Global) ReadSkill(ctx context.Context, name string) (skills.Folder, error) {
	if g.home == "" {
		return skills.Folder{}, fmt.Errorf("%w: this engine does not know the owner's home folder", domain.ErrInvalid)
	}
	real, problem := g.resolve(name, g.places())
	if problem != "" {
		return skills.Folder{}, fmt.Errorf("%w: %s: %s", domain.ErrInvalid, name, problem)
	}
	return readFolder(ctx, real)
}

func (g *Global) resolve(name string, places []string) (string, string) {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\\x00") {
		return "", "is not the name of a skill folder"
	}
	real, err := filepath.EvalSymlinks(filepath.Join(g.listing(), name))
	if err != nil {
		return "", "is a link to a folder that is gone"
	}
	info, err := os.Lstat(real)
	switch {
	case err != nil:
		return "", "cannot be read"
	case !info.IsDir():
		return "", "is not a folder"
	case !within(real, places):
		return "", "is a link that leaves the skill folders of this computer, so it is not read"
	}
	return real, ""
}

func within(real string, places []string) bool {
	for _, place := range places {
		rel, err := filepath.Rel(place, real)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && fs.ValidPath(filepath.ToSlash(rel)) {
			return true
		}
	}
	return false
}
