package review

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type fileLines struct {
	count int
	err   error
}

type citedFiles struct {
	git    Git
	places []Place
	cache  map[string]fileLines
}

func (c *citedFiles) check(ctx context.Context, path string, line int) error {
	if !filepath.IsLocal(path) {
		return fmt.Errorf("the path %q is not a path inside the commit", path)
	}
	place, inside, err := placeOfPath(c.places, path)
	if err != nil {
		return err
	}
	lines, seen := c.cache[path]
	if !seen {
		if place.Folder != nil {
			lines.count, lines.err = c.git.FolderLines(ctx, place.Repository.String(), inside)
		} else {
			lines.count, lines.err = c.git.LineCount(ctx, place.Repository.String(), place.Subject.Commit(), inside)
		}
		c.cache[path] = lines
	}
	switch {
	case lines.err != nil:
		return fmt.Errorf("the path %q is not a regular file in the commit: %w", path, lines.err)
	case line < 1 || line > lines.count:
		return fmt.Errorf("the line %d is not in %s, which has %d lines", line, path, lines.count)
	}
	return nil
}

func (s *Service) checkCitations(ctx context.Context, sess *session, in domain.VerdictInput) (domain.VerdictInput, int, error) {
	files := &citedFiles{git: s.git, places: sess.places, cache: map[string]fileLines{}}
	for _, category := range in.Categories {
		for _, cite := range category.Evidence {
			if err := files.check(ctx, cite.Path, cite.Line); err != nil {
				return domain.VerdictInput{}, 0, fmt.Errorf("%w: the evidence for %s cites %s:%d, but %v", domain.ErrInvalid, category.Category, cite.Path, cite.Line, err)
			}
		}
	}
	checked := in
	checked.Findings = slices.Clone(in.Findings)
	unplaced := 0
	for i, f := range checked.Findings {
		if f.Path == "" || f.Line < 1 {
			continue
		}
		if files.check(ctx, f.Path, f.Line) != nil {
			checked.Findings[i].Path, checked.Findings[i].Line = "", 0
			unplaced++
		}
	}
	return checked, unplaced, nil
}
