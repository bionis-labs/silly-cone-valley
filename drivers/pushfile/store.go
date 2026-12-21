package pushfile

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
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/push"
)

const (
	stateName       = "state.json"
	accountName     = "service-account.json"
	maxStateBytes   = 256 << 10
	maxAccountBytes = push.MaxServiceAccountBytes
	version         = 1
	tempInfix       = ".tmp-"
	badInfix        = ".bad-"
	badTime         = "20060102T150405Z"
	maxBadNames     = 100
)

type settingsDTO struct {
	ProjectID string `json:"project_id"`
	AppID     string `json:"app_id"`
	APIKey    string `json:"api_key"`
	SenderID  string `json:"sender_id"`
}

type registrationDTO struct {
	Token  string    `json:"token"`
	Remote string    `json:"remote"`
	Phone  string    `json:"phone"`
	At     time.Time `json:"at"`
}

type stateDTO struct {
	Version       int               `json:"version"`
	Enabled       bool              `json:"enabled"`
	Settings      *settingsDTO      `json:"settings,omitempty"`
	Registrations []registrationDTO `json:"registrations"`
}

type Store struct {
	mu  sync.Mutex
	dir string
	now func() time.Time
	log *slog.Logger
}

var _ push.Store = (*Store)(nil)

func New(dir string, now func() time.Time, log *slog.Logger) *Store {
	return &Store{dir: dir, now: now, log: log}
}

func (s *Store) Load(ctx context.Context) (push.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, found, err := s.read(ctx, stateName, maxStateBytes)
	if !found || err != nil {
		return push.State{}, err
	}
	var dto stateDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		s.moveAside(ctx, stateName, "it is not a push file of this version")
		return push.State{}, nil
	}
	state := push.State{Enabled: dto.Enabled}
	if dto.Settings != nil {
		state.Settings = &domain.FirebaseSettings{ProjectID: dto.Settings.ProjectID, AppID: dto.Settings.AppID, APIKey: dto.Settings.APIKey, SenderID: dto.Settings.SenderID}
	}
	for _, r := range dto.Registrations {
		state.Registrations = append(state.Registrations, push.Registration{Token: r.Token, Remote: r.Remote, Phone: r.Phone, At: r.At})
	}
	return state, nil
}

func (s *Store) Save(ctx context.Context, state push.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dto := stateDTO{Version: version, Enabled: state.Enabled, Registrations: []registrationDTO{}}
	if state.Settings != nil {
		dto.Settings = &settingsDTO{ProjectID: state.Settings.ProjectID, AppID: state.Settings.AppID, APIKey: state.Settings.APIKey, SenderID: state.Settings.SenderID}
	}
	for _, r := range state.Registrations {
		dto.Registrations = append(dto.Registrations, registrationDTO{Token: r.Token, Remote: r.Remote, Phone: r.Phone, At: r.At})
	}
	data, err := json.Marshal(dto)
	if err != nil {
		return fmt.Errorf("pushfile: encode: %w", err)
	}
	return s.write(ctx, stateName, data)
}

func (s *Store) ReadServiceAccount(ctx context.Context) (domain.ServiceAccount, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, found, err := s.read(ctx, accountName, maxAccountBytes)
	if !found || err != nil {
		return domain.ServiceAccount{}, false, err
	}
	account, err := domain.ParseServiceAccount(data)
	if err != nil {
		s.moveAside(ctx, accountName, "it is not a service account key file")
		return domain.ServiceAccount{}, false, nil
	}
	return account, true, nil
}

func (s *Store) WriteServiceAccount(ctx context.Context, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.write(ctx, accountName, data)
}

func (s *Store) ReadPicked(ctx context.Context, path string, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) {
		return nil, push.ErrFileUnreadable
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, push.ErrFileUnreadable
	}
	opened, err := os.Open(path)
	if err != nil {
		return nil, push.ErrFileUnreadable
	}
	defer opened.Close()
	data, err := io.ReadAll(io.LimitReader(opened, int64(limit)))
	if err != nil {
		return nil, push.ErrFileUnreadable
	}
	return data, nil
}

func (s *Store) read(ctx context.Context, name string, limit int64) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	root, err := os.OpenRoot(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("pushfile: open the push folder: %w", err)
	}
	defer root.Close()
	removeLeftovers(root, name)
	info, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("pushfile: look at %s: %w", name, err)
	case !info.Mode().IsRegular() || info.Size() > limit:
		s.moveAside(ctx, name, "it is a link, not a plain file, or too large")
		return nil, false, nil
	}
	opened, err := root.Open(name)
	if err != nil {
		return nil, false, fmt.Errorf("pushfile: open %s: %w", name, err)
	}
	defer opened.Close()
	data, err := io.ReadAll(io.LimitReader(opened, limit+1))
	if err != nil {
		return nil, false, fmt.Errorf("pushfile: read %s: %w", name, err)
	}
	if int64(len(data)) > limit {
		s.moveAside(ctx, name, "it is too large")
		return nil, false, nil
	}
	return data, true, nil
}

func (s *Store) moveAside(ctx context.Context, name, reason string) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		s.log.WarnContext(ctx, "pushfile: a push file cannot be used and could not be moved aside", "file", name, "reason", reason, "error", err)
		return
	}
	defer root.Close()
	stamp := s.now().UTC().Format(badTime)
	for attempt := 1; attempt <= maxBadNames; attempt++ {
		bad := name + badInfix + stamp
		if attempt > 1 {
			bad = fmt.Sprintf("%s-%d", bad, attempt)
		}
		if _, err := root.Lstat(bad); err == nil {
			continue
		}
		if err := root.Rename(name, bad); err != nil {
			s.log.WarnContext(ctx, "pushfile: a push file cannot be used and could not be moved aside", "file", name, "reason", reason, "error", err)
			return
		}
		s.log.WarnContext(ctx, "pushfile: a push file cannot be used, it was moved aside", "file", name, "moved_to", bad, "reason", reason)
		return
	}
	s.log.WarnContext(ctx, "pushfile: a push file cannot be used and too many unusable ones are set aside", "file", name, "reason", reason)
}

func (s *Store) write(ctx context.Context, name string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("pushfile: make the push folder: %w", err)
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return fmt.Errorf("pushfile: open the push folder: %w", err)
	}
	defer root.Close()
	temporary := name + tempInfix + rand.Text()
	opened, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("pushfile: write: %w", err)
	}
	defer root.Remove(temporary)
	_, writeErr := opened.Write(data)
	if writeErr == nil {
		writeErr = opened.Sync()
	}
	if err := errors.Join(writeErr, opened.Close()); err != nil {
		return fmt.Errorf("pushfile: write: %w", err)
	}
	if err := root.Rename(temporary, name); err != nil {
		return fmt.Errorf("pushfile: replace: %w", err)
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
