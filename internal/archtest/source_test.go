package archtest

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

const modulePath = "github.com/bionis-labs/silly-cone-valley"

type sourceFile struct {
	Path       string
	Layer      string
	Package    string
	IsTest     bool
	File       *ast.File
	Fset       *token.FileSet
	ImportPath []string
}

var skippedPaths = []string{".git", ".task", ".wails", ".claude", "bin", "build", "frontend/node_modules", "frontend/dist", "frontend/bindings"}

func skipped(rel string) bool { return slices.Contains(skippedPaths, filepath.ToSlash(rel)) }

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "go.mod not found above the test directory")
		dir = parent
	}
}

var (
	sourcesOnce sync.Once
	sources     []sourceFile
	sourcesErr  error
)

func loadSources(t *testing.T) []sourceFile {
	t.Helper()
	sourcesOnce.Do(func() { sources, sourcesErr = readSources(repoRoot(t)) })
	require.NoError(t, sourcesErr)
	return sources
}

func readSources(root string) ([]sourceFile, error) {
	var files []sourceFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if skipped(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, sourceFile{
			Path:       filepath.ToSlash(rel),
			Layer:      layerOf(filepath.ToSlash(rel)),
			Package:    parsed.Name.Name,
			IsTest:     strings.HasSuffix(path, "_test.go"),
			File:       parsed,
			Fset:       fset,
			ImportPath: importsOf(parsed),
		})
		return nil
	})
	if err == nil && len(files) == 0 {
		err = errors.New("no source files found")
	}
	return files, err
}

func importsOf(f *ast.File) []string {
	out := make([]string, 0, len(f.Imports))
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err == nil {
			out = append(out, path)
		}
	}
	return out
}

func layerOf(rel string) string {
	first, _, _ := strings.Cut(rel, "/")
	return first
}

func production(files []sourceFile) []sourceFile {
	return slices.DeleteFunc(slices.Clone(files), func(f sourceFile) bool { return f.IsTest })
}

func inModule(importPath string) (string, bool) {
	rest, ok := strings.CutPrefix(importPath, modulePath+"/")
	if !ok {
		return "", false
	}
	layer, _, _ := strings.Cut(rest, "/")
	return layer, true
}

func isStdlib(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

func TestSource_OnlyTheRepositorysOwnBuildFoldersAreSkippedNotEveryFolderWithTheSameName(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"build": true, "bin": true, ".git": true, ".claude": true, ".task": true, ".wails": true,
		"frontend/node_modules": true, "frontend/dist": true, "frontend/bindings": true,
		"usecases/build": false, "domain/bin": false, "drivers/dist": false, "tools/node_modules": false, "internal/bindings": false, "frontend/src": false,
	}
	for rel, want := range cases {
		if got := skipped(rel); got != want {
			t.Errorf("skipped(%q) = %v, want %v", rel, got, want)
		}
	}
}
