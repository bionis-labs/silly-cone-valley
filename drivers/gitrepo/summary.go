package gitrepo

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const (
	summaryEntries   = 200
	summaryFolders   = 40
	summaryNameRunes = 100
	summaryReadme    = 4000
	summaryListing   = 1 << 20
)

type summaryEntry struct {
	name   string
	folder bool
}

func (g *Git) Summary(ctx context.Context, repository domain.Repository, commit domain.GitHash) (goal.RepoSummary, error) {
	top, err := g.listTree(ctx, repository, commit.String())
	if err != nil {
		return goal.RepoSummary{}, err
	}
	return goal.RepoSummary{Tree: g.treeLines(ctx, repository, commit, top), Readme: g.readme(ctx, repository, commit)}, nil
}

func (g *Git) treeLines(ctx context.Context, repository domain.Repository, commit domain.GitHash, top []summaryEntry) []string {
	lines := make([]string, 0, summaryEntries)
	for _, e := range top[:min(len(top), summaryEntries)] {
		lines = append(lines, label(e.name, e.folder))
	}
	expanded := 0
	for _, e := range top {
		if len(lines) >= summaryEntries || expanded >= summaryFolders {
			break
		}
		if !e.folder {
			continue
		}
		expanded++
		children, err := g.listTree(ctx, repository, commit.String()+":"+e.name)
		if err != nil {
			continue
		}
		for _, child := range children {
			if len(lines) >= summaryEntries {
				break
			}
			lines = append(lines, label(e.name+"/"+child.name, child.folder))
		}
	}
	slices.Sort(lines)
	return lines
}

func label(name string, folder bool) string {
	name = cleanName(name)
	if folder {
		return name + "/"
	}
	return name
}

func cleanName(name string) string {
	name = strings.ToValidUTF8(name, "?")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, name)
	if utf8.RuneCountInString(name) > summaryNameRunes {
		name = string([]rune(name)[:summaryNameRunes])
	}
	return name
}

func (g *Git) listTree(ctx context.Context, repository domain.Repository, treeish string) ([]summaryEntry, error) {
	out, _, err := g.run(ctx, invocation{dir: repository.String(), limit: summaryListing}, "ls-tree", "-z", "--end-of-options", treeish)
	if err != nil {
		return nil, err
	}
	var entries []summaryEntry
	for record := range bytes.SplitSeq(out, []byte{0}) {
		meta, name, ok := strings.Cut(string(record), "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, fmt.Errorf("gitrepo: unexpected ls-tree line %q", record)
		}
		entries = append(entries, summaryEntry{name: name, folder: fields[1] == "tree"})
	}
	slices.SortFunc(entries, func(a, b summaryEntry) int { return strings.Compare(a.name, b.name) })
	return entries, nil
}

func (g *Git) readme(ctx context.Context, repository domain.Repository, commit domain.GitHash) string {
	object := commit.String() + ":README.md"
	if kind, _, err := g.run(ctx, invocation{dir: repository.String()}, "cat-file", "-t", object); err != nil || strings.TrimSpace(string(kind)) != "blob" {
		return ""
	}
	out, _, err := g.run(ctx, invocation{dir: repository.String(), limit: summaryReadme}, "cat-file", "blob", object)
	if err != nil {
		return ""
	}
	text := strings.ToValidUTF8(string(out), "?")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, text)
}
