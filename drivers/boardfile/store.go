package boardfile

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
)

const (
	maxFileBytes = 256 << 10
	tempInfix    = ".tmp-"
	badInfix     = ".bad-"
	badTime      = "20060102T150405Z"
	maxBadNames  = 100
)

var errSwapped = errors.New("boardfile: the board file changed while it was being read")

type Store struct {
	dir  string
	name string
	now  func() time.Time
	log  *slog.Logger
}

var _ alwaysblue.Store = (*Store)(nil)

func New(path string, now func() time.Time, log *slog.Logger) *Store {
	return &Store{dir: filepath.Dir(path), name: filepath.Base(path), now: now, log: log}
}

func (s *Store) Load(ctx context.Context) (domain.Board, error) {
	if err := ctx.Err(); err != nil {
		return domain.Board{}, err
	}
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.EmptyBoard(), nil
	}
	if err != nil {
		return domain.Board{}, fmt.Errorf("boardfile: open the app folder: %w", err)
	}
	defer root.Close()
	s.removeLeftovers(root)
	info, err := root.Lstat(s.name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return domain.EmptyBoard(), nil
	case err != nil:
		return domain.Board{}, fmt.Errorf("boardfile: look at the board file: %w", err)
	case !info.Mode().IsRegular():
		return s.setAside(ctx, root, "it is a link or not a plain file")
	case info.Size() > maxFileBytes:
		return s.setAside(ctx, root, "it is larger than 256 KB")
	}
	data, err := readRegular(root, s.name, info)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return s.setAside(ctx, root, "it cannot be opened")
	case err != nil:
		return domain.Board{}, fmt.Errorf("boardfile: read the board file: %w", err)
	}
	board, err := decode(data)
	if err != nil {
		return s.setAside(ctx, root, err.Error())
	}
	return board, nil
}

func readRegular(root *os.Root, name string, listed fs.FileInfo) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(listed, opened) {
		return nil, errSwapped
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, errSwapped
	}
	return data, nil
}

func (s *Store) removeLeftovers(root *os.Root) {
	dir, err := root.Open(".")
	if err != nil {
		return
	}
	entries, err := dir.ReadDir(-1)
	dir.Close()
	if err != nil {
		return
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), s.name+tempInfix) && e.Type().IsRegular() {
			_ = root.Remove(e.Name())
		}
	}
}

func (s *Store) setAside(ctx context.Context, root *os.Root, reason string) (domain.Board, error) {
	stamp := s.now().UTC().Format(badTime)
	for attempt := 1; attempt <= maxBadNames; attempt++ {
		bad := s.name + badInfix + stamp
		if attempt > 1 {
			bad = fmt.Sprintf("%s-%d", bad, attempt)
		}
		if _, err := root.Lstat(bad); err == nil {
			continue
		}
		if err := root.Rename(s.name, bad); err != nil {
			return domain.Board{}, fmt.Errorf("boardfile: move the unreadable board file aside: %w", err)
		}
		s.log.WarnContext(ctx, "boardfile: the Always Blue board file could not be used, it was moved aside and the board starts empty", "moved_to", bad, "reason", reason)
		return domain.EmptyBoard(), nil
	}
	return domain.Board{}, fmt.Errorf("boardfile: %d unreadable board files are already set aside", maxBadNames)
}

func (s *Store) Save(ctx context.Context, board domain.Board) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := encode(board)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("boardfile: make the app folder: %w", err)
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return fmt.Errorf("boardfile: open the app folder: %w", err)
	}
	defer root.Close()
	return swap(root, s.name, data)
}

func swap(root *os.Root, name string, data []byte) error {
	temporary := name + tempInfix + rand.Text()
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("boardfile: write the board file: %w", err)
	}
	defer root.Remove(temporary)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("boardfile: write the board file: %w", err)
	}
	if err := root.Rename(temporary, name); err != nil {
		return fmt.Errorf("boardfile: replace the board file: %w", err)
	}
	return nil
}
