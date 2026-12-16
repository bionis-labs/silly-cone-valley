package prefsfile

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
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
	"github.com/bionis-labs/silly-cone-valley/usecases/notifyprefs"
)

const (
	maxFileBytes = 16 << 10
	version      = 1
	tempInfix    = ".tmp-"
	badInfix     = ".bad-"
	badTime      = "20060102T150405Z"
	maxBadNames  = 100
)

type fileDTO struct {
	Version  int      `json:"version"`
	Disabled []string `json:"disabled"`
	Quiet    string   `json:"quiet"`
}

type file struct {
	dir  string
	name string
	what string
	now  func() time.Time
	log  *slog.Logger
}

func fileAt(path, what string, now func() time.Time, log *slog.Logger) file {
	return file{dir: filepath.Dir(path), name: filepath.Base(path), what: what, now: now, log: log}
}

type Store struct{ file file }

var _ notifyprefs.Store = (*Store)(nil)

func New(path string, now func() time.Time, log *slog.Logger) *Store {
	return &Store{file: fileAt(path, "notification settings", now, log)}
}

func (s *Store) Load(ctx context.Context) (domain.NotifyPrefs, bool, error) {
	data, found, err := s.file.read(ctx)
	if !found || err != nil {
		return domain.NotifyPrefs{}, false, err
	}
	var dto fileDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		return domain.NotifyPrefs{}, false, s.file.unusable(ctx, "it is not a notification settings file of this version")
	}
	prefs, err := domain.NewNotifyPrefs(dto.Disabled, dto.Quiet)
	if err != nil {
		return domain.NotifyPrefs{}, false, s.file.unusable(ctx, err.Error())
	}
	return prefs, true, nil
}

func (s *Store) Save(ctx context.Context, prefs domain.NotifyPrefs) error {
	disabled := make([]string, 0, len(prefs.Disabled()))
	for _, kind := range prefs.Disabled() {
		disabled = append(disabled, string(kind))
	}
	data, err := json.Marshal(fileDTO{Version: version, Disabled: disabled, Quiet: prefs.Quiet().String()})
	if err != nil {
		return fmt.Errorf("prefsfile: encode: %w", err)
	}
	return s.file.write(ctx, data)
}

func (f file) read(ctx context.Context) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	root, err := os.OpenRoot(f.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("prefsfile: open the app folder: %w", err)
	}
	defer root.Close()
	removeLeftovers(root, f.name)
	info, err := root.Lstat(f.name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("prefsfile: look at the file: %w", err)
	case !info.Mode().IsRegular() || info.Size() > maxFileBytes:
		return nil, false, f.moveAside(ctx, root, "it is a link, not a plain file, or too large")
	}
	opened, err := root.Open(f.name)
	if err != nil {
		return nil, false, f.moveAside(ctx, root, "it cannot be opened")
	}
	defer opened.Close()
	data, err := io.ReadAll(io.LimitReader(opened, maxFileBytes+1))
	if err != nil || len(data) > maxFileBytes {
		return nil, false, f.moveAside(ctx, root, "it cannot be read")
	}
	return data, true, nil
}

func (f file) unusable(ctx context.Context, reason string) error {
	root, err := os.OpenRoot(f.dir)
	if err != nil {
		f.log.WarnContext(ctx, "prefsfile: the "+f.what+" file cannot be used and could not be moved aside, the defaults apply until it is saved again", "reason", reason, "error", err)
		return nil
	}
	defer root.Close()
	return f.moveAside(ctx, root, reason)
}

func (f file) moveAside(ctx context.Context, root *os.Root, reason string) error {
	stamp := f.now().UTC().Format(badTime)
	for attempt := 1; attempt <= maxBadNames; attempt++ {
		bad := f.name + badInfix + stamp
		if attempt > 1 {
			bad = fmt.Sprintf("%s-%d", bad, attempt)
		}
		if _, err := root.Lstat(bad); err == nil {
			continue
		}
		if err := root.Rename(f.name, bad); err != nil {
			f.log.WarnContext(ctx, "prefsfile: the "+f.what+" file cannot be used and could not be moved aside, the defaults apply until it is saved again", "reason", reason, "error", err)
			return nil
		}
		f.log.WarnContext(ctx, "prefsfile: the "+f.what+" file cannot be used, it was moved aside and the defaults apply", "moved_to", bad, "reason", reason)
		return nil
	}
	f.log.WarnContext(ctx, "prefsfile: the "+f.what+" file cannot be used and too many unusable ones are set aside, the defaults apply until it is saved again", "reason", reason)
	return nil
}

func (f file) write(ctx context.Context, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return fmt.Errorf("prefsfile: make the app folder: %w", err)
	}
	root, err := os.OpenRoot(f.dir)
	if err != nil {
		return fmt.Errorf("prefsfile: open the app folder: %w", err)
	}
	defer root.Close()
	temporary := f.name + tempInfix + rand.Text()
	opened, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("prefsfile: write: %w", err)
	}
	defer root.Remove(temporary)
	_, writeErr := opened.Write(data)
	if writeErr == nil {
		writeErr = opened.Sync()
	}
	if err := errors.Join(writeErr, opened.Close()); err != nil {
		return fmt.Errorf("prefsfile: write: %w", err)
	}
	if err := root.Rename(temporary, f.name); err != nil {
		return fmt.Errorf("prefsfile: replace: %w", err)
	}
	return nil
}

func removeLeftovers(root *os.Root, name string) {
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
		if strings.HasPrefix(e.Name(), name+tempInfix) && e.Type().IsRegular() {
			_ = root.Remove(e.Name())
		}
	}
}

func (f file) remove(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := os.OpenRoot(f.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("prefsfile: open the app folder: %w", err)
	}
	defer root.Close()
	if err := root.Remove(f.name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("prefsfile: remove: %w", err)
	}
	return nil
}
