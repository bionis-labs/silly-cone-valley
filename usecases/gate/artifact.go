package gate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const readBatch = 64

type document struct {
	index int
	path  string
	entry Entry
}

type artifactRun struct {
	listing Listing
	files   int
	links   int
}

func (s *Service) artifact(ctx context.Context, r *run, target domain.ArtifactTarget) (domain.ReceiptVerdict, []domain.Evidence, error) {
	if target == domain.ArtifactResearch {
		return s.researchReport(ctx, r)
	}
	changes, err := s.changesOf(ctx, r)
	if err != nil {
		return "", nil, err
	}
	var paths []string
	for _, c := range changes {
		if c.Kind != domain.ChangeDeleted && domain.IsDocumentPath(c.Path) {
			paths = append(paths, c.Path)
		}
	}
	if len(paths) == 0 {
		return domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceArtifact, Summary: "0 documents and 0 links checked"}}, nil
	}
	listing, err := s.tree.Listing(ctx, r.place.Repository, r.place.Subject.Commit())
	if errors.Is(err, ErrTreeTooLarge) {
		return domain.VerdictFail, []domain.Evidence{{Kind: domain.EvidenceArtifact, Summary: "the tree of this commit is too large to list, so the links of the documents cannot be checked"}}, nil
	}
	if err != nil {
		return "", nil, err
	}
	found := &artifactRun{listing: listing}
	problems, err := s.checkDocuments(ctx, r, found, paths)
	if err != nil {
		return "", nil, err
	}
	if len(problems) == 0 {
		return domain.VerdictPass, []domain.Evidence{{Kind: domain.EvidenceArtifact, Summary: fmt.Sprintf("%d documents and %d links checked", found.files, found.links)}}, nil
	}
	return domain.VerdictFail, []domain.Evidence{{Kind: domain.EvidenceArtifact, Summary: clip(listed(problems))}}, nil
}

func (s *Service) changesOf(ctx context.Context, r *run) ([]domain.FileChange, error) {
	if changes, ok := r.changes[r.root]; ok {
		return changes, nil
	}
	if r.place.InPlace {
		return r.place.Changes.FileChanges(), nil
	}
	changes, err := s.tree.Changes(ctx, r.place.Repository, r.place.Base, r.place.Subject)
	if err != nil {
		return nil, err
	}
	r.changes[r.root] = changes
	return changes, nil
}

func (s *Service) checkDocuments(ctx context.Context, r *run, found *artifactRun, paths []string) ([]string, error) {
	problems := make([][]string, len(paths))
	var toRead []document
	for i, path := range paths {
		entry, listed := found.listing[path]
		switch {
		case !listed:
			problems[i] = []string{domain.EchoPath(path) + " is not in the commit"}
		case entry.Kind != EntryFile:
			problems[i] = []string{domain.EchoPath(path) + " is not a regular file: a symlink, a submodule or a folder cannot be a document"}
		default:
			found.files++
			switch {
			case !domain.IsMarkdownPath(path):
			case entry.Size > domain.MaxMarkdownBytes:
				problems[i] = domain.CheckMarkdown(path, entry.Size, nil).Problems
			default:
				toRead = append(toRead, document{index: i, path: path, entry: entry})
			}
		}
	}
	for from := 0; from < len(toRead); from += readBatch {
		batch := toRead[from:min(from+readBatch, len(toRead))]
		files := make([]Entry, len(batch))
		for i, d := range batch {
			files[i] = d.entry
		}
		contents, err := s.tree.Contents(ctx, r.place.Repository, files)
		if err != nil {
			return nil, err
		}
		for i, d := range batch {
			problems[d.index] = checkMarkdown(found, d, contents[i])
		}
	}
	var all []string
	for _, each := range problems {
		all = append(all, each...)
	}
	return all, nil
}

func checkMarkdown(found *artifactRun, d document, content []byte) []string {
	check := domain.CheckMarkdown(d.path, d.entry.Size, content)
	problems := check.Problems
	for _, target := range check.Targets {
		found.links++
		if reason := found.lookup(target.Path); reason != "" {
			problems = append(problems, fmt.Sprintf("%s: the link %s %s (%s)", domain.EchoPath(d.path), target.Quoted(), reason, domain.EchoPath(target.Path)))
		}
	}
	return problems
}

func (a *artifactRun) lookup(path string) string {
	if path == "." {
		return ""
	}
	entry, listed := a.listing[path]
	switch {
	case !listed:
		return "names no file or folder at this commit"
	case entry.Kind == EntryFile || entry.Kind == EntryFolder:
		return ""
	}
	return "names a symlink or a submodule, which is neither a file nor a folder"
}

func listed(problems []string) string {
	if len(problems) <= violationsKept {
		return strings.Join(problems, "\n")
	}
	return strings.Join(problems[:violationsKept], "\n") + fmt.Sprintf("\nand %d more", len(problems)-violationsKept)
}
