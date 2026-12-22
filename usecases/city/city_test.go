package city_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

type projects struct{ project domain.Project }

func (p projects) GetProject(_ context.Context, id domain.ProjectID) (domain.Project, error) {
	if id != p.project.ID() {
		return domain.Project{}, domain.NotFound("project", id)
	}
	return p.project, nil
}

type scanner struct {
	scan  city.Scan
	err   error
	asked []string
	read  city.FileData
}

func (s *scanner) Uncommitted(context.Context, string, domain.GitHash) ([]city.Change, error) {
	return nil, nil
}

func (s *scanner) Committed(context.Context, string, domain.GitHash, domain.GitHash) ([]city.Change, error) {
	return nil, nil
}

func (s *scanner) Differing(context.Context, string, domain.GitHash) (map[string]bool, error) {
	return nil, nil
}

func (s *scanner) HeadOf(context.Context, string) (domain.GitHash, error) {
	return domain.GitHash{}, nil
}

func (s *scanner) Tracked(_ context.Context, root string, _ time.Duration, _ int) (city.Scan, error) {
	s.asked = append(s.asked, root)
	return s.scan, s.err
}

func (s *scanner) Walk(_ context.Context, root string, _ time.Duration, _ int) (city.Scan, error) {
	s.asked = append(s.asked, root)
	return s.scan, s.err
}

func (s *scanner) Read(_ context.Context, root, file string, _ int) (city.FileData, error) {
	s.asked = append(s.asked, root+"|"+file)
	return s.read, s.err
}

func projectOf(t *testing.T) domain.Project {
	t.Helper()
	name, err := domain.ParseName("Town")
	require.NoError(t, err)
	repo, err := domain.ParseRepository("/work/repo")
	require.NoError(t, err)
	folder, err := domain.ParseRepository("/work/notes")
	require.NoError(t, err)
	branch, err := domain.ParseBranch("main")
	require.NoError(t, err)
	project, _ := domain.AddProject("town", name, domain.NewRepositoryRoot("repo", repo, branch), time.Unix(1, 0))
	project, _, err = project.AddRoot(domain.NewFolderRoot("notes", folder), time.Unix(2, 0))
	require.NoError(t, err)
	return project
}

func TestOf_ScansEachRootByItsKindAndDropsHiddenAndVendoredFiles(t *testing.T) {
	repos := &scanner{scan: city.Scan{Files: []city.File{{Path: "a/b.go", Size: 3, Churn: 2}, {Path: "node_modules/x.js"}, {Path: ".github/w.yml"}}, Truncated: true}}
	folders := &scanner{scan: city.Scan{Files: []city.File{{Path: "n.md", Size: 1}}}}
	service := city.New(projects{projectOf(t)}, repos, folders, func() time.Time { return time.Unix(5, 0) })

	got, err := service.Of(t.Context(), "town")

	require.NoError(t, err)
	require.Equal(t, []string{"/work/repo"}, repos.asked)
	require.Equal(t, []string{"/work/notes"}, folders.asked)
	require.Len(t, got.Roots, 2)
	require.Equal(t, []city.File{{Path: "a/b.go", Size: 3, Churn: 2}}, got.Roots[0].Files)
	require.True(t, got.Roots[0].Truncated)
	require.Equal(t, domain.RootFolder, got.Roots[1].Kind)
}

func TestOf_ReportsARootThatCannotBeReadAndKeepsTheRest(t *testing.T) {
	repos := &scanner{err: errors.New("boom")}
	folders := &scanner{scan: city.Scan{Files: []city.File{{Path: "n.md"}}}}
	service := city.New(projects{projectOf(t)}, repos, folders, time.Now)

	got, err := service.Of(t.Context(), "town")

	require.NoError(t, err)
	require.NotEmpty(t, got.Roots[0].Failed)
	require.Empty(t, got.Roots[0].Files)
	require.Len(t, got.Roots[1].Files, 1)
}

func TestOf_RefusesAnUnknownProject(t *testing.T) {
	service := city.New(projects{projectOf(t)}, &scanner{}, &scanner{}, time.Now)

	_, err := service.Of(t.Context(), "nope")

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSkipped_HiddenAndVendoredFoldersAtAnyDepth(t *testing.T) {
	require.True(t, city.Skipped("a/node_modules/b.js"))
	require.True(t, city.Skipped(".github/x"))
	require.False(t, city.Skipped("src/main.go"))
	require.False(t, city.Skipped(".gitignore"))
}

func TestFile_NamesTheKindOfWhatTheRootHoldsAndRefusesAPathOutsideIt(t *testing.T) {
	folders := &scanner{}
	service := city.New(projects{projectOf(t)}, &scanner{}, folders, time.Now)
	cases := map[string]struct {
		path, kind string
		data       string
	}{
		"a pdf":      {"docs/spec.pdf", "pdf", "%PDF-1.7 rest"},
		"an image":   {"a.png", "image", "\x89PNG\r\n\x1a\nrest"},
		"markdown":   {"README.md", "markdown", "# Hi"},
		"plain code": {"main.go", "text", "package main"},
		"a page":     {"site/index.html", "html", "<html></html>"},
		"binary":     {"blob.bin", "file", "\x00\x01\x02"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			folders.read = city.FileData{Data: []byte(c.data)}

			got, err := service.File(t.Context(), "town", "notes", c.path)

			require.NoError(t, err)
			require.Equal(t, c.kind, got.Kind)
			require.Equal(t, c.path[strings.LastIndex(c.path, "/")+1:], got.Name)
		})
	}
	for _, bad := range []string{"", ".", "/etc/passwd", "../x", "a/../../x", `a\b`} {
		_, err := service.File(t.Context(), "town", "notes", bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	_, err := service.File(t.Context(), "town", "nowhere", "a.md")
	require.ErrorIs(t, err, domain.ErrNotFound)
}
