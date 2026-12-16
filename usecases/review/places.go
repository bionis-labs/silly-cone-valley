package review

import (
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Place struct {
	Root       domain.RootID
	Repository domain.Repository
	Base       domain.GitHash
	Subject    domain.Subject
	Folder     *FolderPlace
}

type FolderPlace struct {
	Root domain.RootID
	Home domain.Repository
}

func PlacesOf(t domain.Task, p domain.Project) []Place {
	delivered := t.Delivery().Roots()
	single := len(delivered) == 1
	if len(delivered) == 0 || single && !delivered[0].InFolder() {
		return nil
	}
	places := make([]Place, 0, len(delivered))
	for _, d := range delivered {
		root, ok := p.Root(d.Root)
		if !ok {
			continue
		}
		place := Place{Root: d.Root, Repository: root.Repository(), Base: t.Pin().Base(d.Root), Subject: d.Subject}
		if root.IsFolder() {
			place.Folder = &FolderPlace{Root: d.Root, Home: p.Home().Repository()}
		}
		if single {
			place.Root = ""
		}
		places = append(places, place)
	}
	return places
}

func (f FolderPlace) backupOf(task domain.TaskID) string { return f.Home.RootBackup(task, f.Root) }

func (r Request) places() []Place {
	if len(r.Places) > 0 {
		return r.Places
	}
	return []Place{{Repository: r.Repository, Base: r.Task.Pin().Base(""), Subject: r.Subject}}
}

func (p Place) changed() bool { return p.Subject != domain.Subject{} }

func (p Place) commit() string {
	if p.Folder != nil {
		return ""
	}
	return p.Subject.Commit().String()
}

func (p Place) path(file string) string {
	if p.Root == "" {
		return file
	}
	return p.Root.String() + "/" + file
}

func placeOfPath(places []Place, path string) (Place, string, error) {
	if len(places) == 1 && places[0].Root == "" {
		return places[0], path, nil
	}
	root, rest, _ := strings.Cut(path, "/")
	for _, p := range places {
		switch {
		case p.Root.String() != root:
		case !p.changed():
			return Place{}, "", fmt.Errorf("the root %s did not change in this submission", root)
		default:
			return p, rest, nil
		}
	}
	return Place{}, "", fmt.Errorf("the path %q does not start with the id of a root of this task", path)
}

func rootsNote(sess *session) string {
	if len(sess.places) < 2 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\nThis task's project has %d roots. Each root that changed is checked out at its submitted commit: the first is the folder you work in and the others were added to your session. Paths in the brief, the diff and your verdict start with the root's id, as in %s/<path>:\n", len(sess.places), sess.places[0].Root)
	for _, p := range sess.places {
		switch {
		case !p.changed():
			fmt.Fprintf(&b, "- %s: unchanged, nothing to review there\n", p.Root)
		case p.Folder != nil:
			fmt.Fprintf(&b, "- %s: %s, the owner's own folder, changed in place (no commit)\n", p.Root, sess.dirs[p.Root])
		default:
			fmt.Fprintf(&b, "- %s: %s, commit %s\n", p.Root, sess.dirs[p.Root], p.Subject.Commit())
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func folderNote(sess *session) string {
	if !slices.ContainsFunc(sess.places, func(p Place) bool { return p.Folder != nil && p.changed() }) {
		return ""
	}
	return "\n\nA folder root is the owner's own folder, which the builder changed in place: it has no commit and no history, and other tasks of the project may change it at the same time. The brief lists the files the engine saw added, changed and removed there between the task's start and its hand-in (from a list of every file's path, size, time and mode, never its content). The diff tool shows each such text file of at most 64 KiB, up to 256 KiB in all: as a diff against the copy the builder kept before changing it when there is one, otherwise the whole file as it is now. Read the files in the folder itself for the rest, and do not change them."
}
