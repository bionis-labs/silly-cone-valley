package domain

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxManifestEntries = 200_000
	MaxListedChanges   = 500
)

type ManifestEntry struct {
	Path    string
	Size    int64
	ModTime int64
	Mode    fs.FileMode
}

type Manifest struct{ entries []ManifestEntry }

func NewManifest(entries []ManifestEntry) (Manifest, error) {
	if len(entries) > MaxManifestEntries {
		return Manifest{}, invalid("manifest", "has more than "+strconv.Itoa(MaxManifestEntries)+" files")
	}
	sorted := slices.SortedFunc(slices.Values(entries), func(a, b ManifestEntry) int { return cmp.Compare(a.Path, b.Path) })
	for i, e := range sorted {
		switch {
		case !localPath(e.Path):
			return Manifest{}, invalid("manifest", "has a path that is not inside the folder")
		case i > 0 && sorted[i-1].Path == e.Path:
			return Manifest{}, invalid("manifest", "names a path twice")
		}
	}
	return Manifest{entries: sorted}, nil
}

func localPath(p string) bool {
	return p != "" && p != "." && p != ".." && path.Clean(p) == p && !path.IsAbs(p) && !strings.HasPrefix(p, "../")
}

func (m Manifest) Entries() []ManifestEntry { return slices.Clone(m.entries) }

func (m Manifest) Len() int { return len(m.entries) }

func (m Manifest) Without(skip func(path string) bool) Manifest {
	return Manifest{entries: slices.DeleteFunc(m.Entries(), func(e ManifestEntry) bool { return skip(e.Path) })}
}

func (m Manifest) Digest() GitHash {
	lines := make([]string, 0, len(m.entries))
	for _, e := range m.entries {
		lines = append(lines, e.Path+"\x00"+strconv.FormatInt(e.Size, 10)+"\x00"+strconv.FormatInt(e.ModTime, 10)+"\x00"+strconv.FormatUint(uint64(e.Mode), 8))
	}
	return GitHash{hex: digest(lines)}
}

func (m Manifest) Diff(after Manifest) FolderChanges {
	var added, changed, removed []string
	before, now := m.entries, after.entries
	i, j := 0, 0
	for i < len(before) || j < len(now) {
		switch {
		case j == len(now) || i < len(before) && before[i].Path < now[j].Path:
			removed = append(removed, before[i].Path)
			i++
		case i == len(before) || now[j].Path < before[i].Path:
			added = append(added, now[j].Path)
			j++
		default:
			if before[i] != now[j] {
				changed = append(changed, now[j].Path)
			}
			i++
			j++
		}
	}
	var c FolderChanges
	c.Changed = c.fill(changed)
	c.Removed = c.fill(removed)
	c.Added = c.fill(added)
	return c
}

type FolderChanges struct {
	Added   []string
	Changed []string
	Removed []string
	Left    int
}

func (c *FolderChanges) fill(paths []string) []string {
	room := max(MaxListedChanges-c.listed(), 0)
	if len(paths) <= room {
		return paths
	}
	c.Left += len(paths) - room
	if room == 0 {
		return nil
	}
	return slices.Clone(paths[:room])
}

func (c FolderChanges) listed() int { return len(c.Added) + len(c.Changed) + len(c.Removed) }

func (c FolderChanges) Count() int { return c.listed() + c.Left }

func (c FolderChanges) IsZero() bool { return c.Count() == 0 }

func (c FolderChanges) FileChanges() []FileChange {
	out := make([]FileChange, 0, c.listed())
	for _, list := range []struct {
		paths []string
		kind  ChangeKind
	}{{c.Added, ChangeAdded}, {c.Changed, ChangeModified}, {c.Removed, ChangeDeleted}} {
		for _, p := range list.paths {
			out = append(out, FileChange{Path: p, Kind: list.kind})
		}
	}
	return out
}

func (c FolderChanges) check(root RootID) error {
	for _, p := range slices.Concat(c.Added, c.Changed, c.Removed) {
		if !localPath(p) {
			return invalid("delivery", "lists a path outside the folder of the root "+root.String())
		}
	}
	if c.listed() > MaxListedChanges || c.Left < 0 {
		return invalid("delivery", "lists too many changes for the root "+root.String())
	}
	return nil
}

const leftNamesPerRoot = 5

func LeftInPlace(subjects []RootSubject) string {
	note := ""
	for _, names := range []int{leftNamesPerRoot, 0} {
		var parts []string
		for _, s := range subjects {
			if !s.Changes.IsZero() {
				parts = append(parts, s.Changes.left(s.Root, names))
			}
		}
		if len(parts) == 0 {
			return ""
		}
		if note = "Left changed in place and not handed in: " + strings.Join(parts, "; ") + "."; utf8.RuneCountInString(note) <= maxBlockRunes {
			return note
		}
	}
	return ClipAtWord(note, maxBlockRunes)
}

func (c FolderChanges) left(root RootID, most int) string {
	count := strconv.Itoa(c.Count()) + " files"
	if c.Count() == 1 {
		count = "1 file"
	}
	var kinds []string
	shown := 0
	for _, k := range []struct {
		word  string
		paths []string
	}{{"changed", c.Changed}, {"removed", c.Removed}, {"added", c.Added}} {
		take := min(len(k.paths), most-shown)
		if take <= 0 {
			continue
		}
		names := make([]string, take)
		for i, p := range k.paths[:take] {
			names[i] = OneLine(p)
		}
		kinds = append(kinds, k.word+" "+strings.Join(names, ", "))
		shown += take
	}
	if most > 0 && c.Count() > shown {
		kinds = append(kinds, "and "+strconv.Itoa(c.Count()-shown)+" more")
	}
	if len(kinds) == 0 {
		return root.String() + " (" + count + ")"
	}
	return root.String() + " (" + count + ": " + strings.Join(kinds, ", ") + ")"
}

func FolderSubject(after Manifest, changes FolderChanges) Subject {
	if changes.IsZero() {
		return Subject{}
	}
	return Subject{commit: after.Digest(), tree: GitHash{hex: digest(changes.Added, changes.Changed, changes.Removed, []string{strconv.Itoa(changes.Left)})}}
}
