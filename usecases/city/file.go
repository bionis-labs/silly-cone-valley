package city

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	KindPDF  = "pdf"
	pdfMedia = "application/pdf"

	maxFileBytes = 64 << 20
)

type FileData struct {
	Data    []byte
	ModTime time.Time
}

type FileView struct {
	Name    string
	Kind    string
	Media   string
	Table   bool
	Size    int
	ModTime time.Time
	Data    []byte
}

type written string

func (w written) String() string { return string(w) }

func (s *Service) File(ctx context.Context, id domain.ProjectID, rootID, file string) (FileView, error) {
	project, err := s.projects.GetProject(ctx, id)
	if err != nil {
		return FileView{}, err
	}
	rel, err := relative(file)
	if err != nil {
		return FileView{}, err
	}
	for _, root := range project.Roots() {
		if root.ID().String() != rootID {
			continue
		}
		got, err := s.folders.Read(ctx, root.Repository().String(), rel, maxFileBytes)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return FileView{}, domain.NotFound("file", written(rel))
		case err != nil:
			return FileView{}, fmt.Errorf("city: read %s: %w", rel, err)
		}
		return viewOf(rel, got)
	}
	return FileView{}, domain.NotFound("root", written(rootID))
}

func relative(file string) (string, error) {
	clean := path.Clean(file)
	if file == "" || clean == "." || strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsRune(file, '\\') || strings.ContainsRune(file, 0) {
		return "", fmt.Errorf("%w: path: must be a file inside the root", domain.ErrInvalid)
	}
	return clean, nil
}

func viewOf(rel string, got FileData) (FileView, error) {
	content, err := domain.ReadShareContent(bytes.NewReader(got.Data))
	if err != nil {
		return FileView{}, err
	}
	shared := domain.ParseShareFile(path.Base(rel), content)
	view := FileView{Name: shared.Name, Kind: string(shared.Kind), Media: shared.Media, Table: shared.Table, Size: shared.Size, ModTime: got.ModTime, Data: got.Data}
	if bytes.HasPrefix(got.Data, []byte("%PDF-")) {
		view.Kind, view.Media, view.Table = KindPDF, pdfMedia, false
	}
	return view, nil
}
