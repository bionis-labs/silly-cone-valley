package skills

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	MaxArchiveBytes   = 256 << 20
	maxUnpackedBytes  = 512 << 20
	maxArchiveEntries = 200000
	maxFoundFolders   = 300
	commitPaxRecord   = "comment"
	archiveUnsafe     = "the archive holds a path that leaves its own folder, so nothing was read"
	archiveUnreadable = "the download is not a readable archive"
)

type Extracted struct {
	Files  []domain.SkillFileData
	Notes  []string
	Commit string
}

type archiveEntry struct {
	rel     string
	header  *tar.Header
	content io.Reader
}

func (e archiveEntry) isFile() bool {
	return e.header.Typeflag == tar.TypeReg || e.header.Typeflag == tar.TypeRegA
}

func walkArchive(archive []byte, visit func(archiveEntry) error) (string, error) {
	zipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", fmt.Errorf("%w: %s", domain.ErrInvalid, archiveUnreadable)
	}
	defer zipped.Close()
	reader := tar.NewReader(io.LimitReader(zipped, maxUnpackedBytes))
	var commit string
	for entries := 0; ; entries++ {
		if entries > maxArchiveEntries {
			return "", fmt.Errorf("%w: the archive holds more than %d entries", domain.ErrTooLarge, maxArchiveEntries)
		}
		header, err := reader.Next()
		switch {
		case errors.Is(err, io.EOF):
			return commit, nil
		case err != nil:
			return "", fmt.Errorf("%w: %s", domain.ErrInvalid, archiveUnreadable)
		case header.Typeflag == tar.TypeXGlobalHeader:
			commit = header.PAXRecords[commitPaxRecord]
			continue
		}
		rel, err := relativeName(header.Name)
		if err != nil {
			return "", err
		}
		if rel == "" {
			continue
		}
		if err := visit(archiveEntry{rel: rel, header: header, content: reader}); err != nil {
			return "", err
		}
	}
}

func relativeName(name string) (string, error) {
	if strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") {
		return "", fmt.Errorf("%w: %s", domain.ErrInvalid, archiveUnsafe)
	}
	segments := strings.Split(strings.TrimSuffix(name, "/"), "/")
	if slices.Contains(segments, "..") {
		return "", fmt.Errorf("%w: %s", domain.ErrInvalid, archiveUnsafe)
	}
	return strings.Join(segments[1:], "/"), nil
}

func hidden(rel string) bool {
	for segment := range strings.SplitSeq(rel, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	return false
}

func SkillFolders(archive []byte) ([]string, string, error) {
	var found []string
	commit, err := walkArchive(archive, func(e archiveEntry) error {
		dir, name := splitLast(e.rel)
		if name != domain.SkillFileName || !e.isFile() || hidden(dir) {
			return nil
		}
		if len(found) >= maxFoundFolders {
			return fmt.Errorf("%w: the repository holds more than %d skills", domain.ErrTooLarge, maxFoundFolders)
		}
		if dir == "" {
			dir = "."
		}
		found = append(found, dir)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	slices.Sort(found)
	return found, commit, nil
}

func splitLast(rel string) (dir, name string) {
	i := strings.LastIndexByte(rel, '/')
	if i < 0 {
		return "", rel
	}
	return rel[:i], rel[i+1:]
}

func ExtractSkill(archive []byte, folder string) (Extracted, error) {
	prefix := folder + "/"
	if folder == "." {
		prefix = ""
	}
	var out Extracted
	seen := false
	commit, err := walkArchive(archive, func(e archiveEntry) error {
		if prefix != "" && e.rel != folder && !strings.HasPrefix(e.rel, prefix) {
			return nil
		}
		seen = true
		inside := strings.TrimPrefix(e.rel, prefix)
		if e.rel == folder || inside == "" {
			return nil
		}
		return out.take(inside, e)
	})
	if err != nil {
		return Extracted{}, err
	}
	if !seen {
		return Extracted{}, fmt.Errorf("%w: the folder %s is not in the archive", domain.ErrNotFound, folder)
	}
	out.Commit = commit
	return out, nil
}

func (x *Extracted) take(inside string, e archiveEntry) error {
	switch {
	case e.header.Typeflag == tar.TypeDir:
		return nil
	case hidden(inside):
		x.Notes = append(x.Notes, inside+": is hidden (a name that starts with a dot)")
		return nil
	case !e.isFile():
		x.Notes = append(x.Notes, inside+": is a link or a special file, and a skill folder has none. Links are never followed")
		return nil
	case len(x.Files) >= domain.MaxSkillFiles:
		return fmt.Errorf("%w: the folder holds more than %d files, the most a skill has", domain.ErrTooLarge, domain.MaxSkillFiles)
	}
	data, err := io.ReadAll(io.LimitReader(e.content, domain.MaxSkillBytes+1))
	if err != nil {
		return fmt.Errorf("%w: %s", domain.ErrInvalid, archiveUnreadable)
	}
	x.Files = append(x.Files, domain.SkillFileData{Path: inside, Data: data})
	return nil
}
