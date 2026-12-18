package mobile

import (
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	hostFileName   = "hosts.json"
	hostFileFormat = 1
	maxHosts       = 64
	maxHostFile    = 256 << 10
	tempInfix      = ".tmp-"
	badInfix       = ".bad-"
	badTime        = "20060102T150405Z"
	maxBadNames    = 100
)

type hostsDTO struct {
	Version int       `json:"version"`
	Hosts   []hostDTO `json:"hosts"`
}

type hostDTO struct {
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	ProxyPort int    `json:"proxy_port"`
	HostKey   string `json:"host_key"`
}

type HostFile struct {
	dir string
	now func() time.Time
	log *slog.Logger
	mu  sync.Mutex
}

func NewHostFile(dir string) *HostFile {
	return &HostFile{dir: dir, now: time.Now, log: slog.Default()}
}

func (f *HostFile) List(ctx context.Context) ([]domain.SavedHost, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	root, err := os.OpenRoot(f.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("hosts: open the app folder: %w", err)
	}
	defer root.Close()
	return f.read(root)
}

func (f *HostFile) Save(ctx context.Context, h domain.SavedHost) error {
	return f.change(ctx, func(saved []domain.SavedHost) ([]domain.SavedHost, error) {
		i := slices.IndexFunc(saved, func(s domain.SavedHost) bool { return s.ID() == h.ID() })
		switch {
		case i >= 0:
			saved[i] = h
		case len(saved) >= maxHosts:
			return nil, &domain.ConflictError{Reason: fmt.Sprintf("At most %d hosts can be saved. Remove one first.", maxHosts)}
		default:
			saved = append(saved, h)
		}
		return saved, nil
	})
}

func (f *HostFile) Remove(ctx context.Context, id domain.HostID) error {
	return f.change(ctx, func(saved []domain.SavedHost) ([]domain.SavedHost, error) {
		i := slices.IndexFunc(saved, func(s domain.SavedHost) bool { return s.ID() == id })
		if i < 0 {
			return nil, nil
		}
		return slices.Delete(saved, i, i+1), nil
	})
}

func (f *HostFile) KeepOrSetPin(ctx context.Context, id domain.HostID, offered []string) (replaced bool, err error) {
	if len(offered) == 0 {
		return false, &domain.ValidationError{Field: "host keys", Reason: "At least one offered host key is required."}
	}
	err = f.change(ctx, func(saved []domain.SavedHost) ([]domain.SavedHost, error) {
		i := slices.IndexFunc(saved, func(s domain.SavedHost) bool { return s.ID() == id })
		if i < 0 {
			return nil, domain.NotFound("saved host", id)
		}
		pin, changedPin := domain.PairPinKept(saved[i].HostKey(), offered)
		replaced = changedPin
		if pin == saved[i].HostKey() {
			return nil, nil
		}
		saved[i] = saved[i].WithHostKey(pin)
		return saved, nil
	})
	return replaced, err
}

func (f *HostFile) change(ctx context.Context, edit func([]domain.SavedHost) ([]domain.SavedHost, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return fmt.Errorf("hosts: make the app folder: %w", err)
	}
	root, err := os.OpenRoot(f.dir)
	if err != nil {
		return fmt.Errorf("hosts: open the app folder: %w", err)
	}
	defer root.Close()
	saved, err := f.read(root)
	if err != nil {
		return err
	}
	changed, err := edit(saved)
	if err != nil || changed == nil {
		return err
	}
	return swap(root, encode(changed))
}

func (f *HostFile) read(root *os.Root) ([]domain.SavedHost, error) {
	removeLeftovers(root)
	info, err := root.Lstat(hostFileName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("hosts: look at the host file: %w", err)
	case !info.Mode().IsRegular():
		return f.setAside(root, "it is a link or not a plain file")
	case info.Size() > maxHostFile:
		return f.setAside(root, "it is larger than 256 KB")
	}
	file, err := root.Open(hostFileName)
	if err != nil {
		return nil, fmt.Errorf("hosts: open the host file: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxHostFile+1))
	if err != nil {
		return nil, fmt.Errorf("hosts: read the host file: %w", err)
	}
	saved, err := decode(data)
	if err != nil {
		return f.setAside(root, err.Error())
	}
	return saved, nil
}

func decode(data []byte) ([]domain.SavedHost, error) {
	var dto hostsDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil {
		return nil, errors.New("it is not the host list this app writes")
	}
	if dto.Version != hostFileFormat || len(dto.Hosts) > maxHosts {
		return nil, errors.New("it is not the host list this app writes")
	}
	saved := make([]domain.SavedHost, 0, len(dto.Hosts))
	seen := map[domain.HostID]bool{}
	for _, h := range dto.Hosts {
		host := domain.RestoreSavedHost(h.Name, h.Host, h.Port, h.User, h.ProxyPort, h.HostKey)
		if seen[host.ID()] {
			return nil, errors.New("it lists the same host twice")
		}
		seen[host.ID()] = true
		saved = append(saved, host)
	}
	return saved, nil
}

func encode(saved []domain.SavedHost) []byte {
	dto := hostsDTO{Version: hostFileFormat, Hosts: make([]hostDTO, 0, len(saved))}
	for _, h := range saved {
		dto.Hosts = append(dto.Hosts, hostDTO{Name: h.Name(), Host: h.Host(), Port: h.Port(), User: h.User(), ProxyPort: h.ProxyPort(), HostKey: h.HostKey()})
	}
	data, _ := json.Marshal(dto, jsontext.WithIndent("  "))
	return append(data, '\n')
}

func (f *HostFile) setAside(root *os.Root, reason string) ([]domain.SavedHost, error) {
	stamp := f.now().UTC().Format(badTime)
	for attempt := 1; attempt <= maxBadNames; attempt++ {
		bad := hostFileName + badInfix + stamp
		if attempt > 1 {
			bad = fmt.Sprintf("%s-%d", bad, attempt)
		}
		if _, err := root.Lstat(bad); err == nil {
			continue
		}
		if err := root.Rename(hostFileName, bad); err != nil {
			return nil, fmt.Errorf("hosts: move the unreadable host file aside: %w", err)
		}
		f.log.Warn("hosts: the host file could not be used, it was moved aside and the list starts empty", "moved_to", bad, "reason", reason)
		return nil, nil
	}
	return nil, fmt.Errorf("hosts: %d unreadable host files are already set aside", maxBadNames)
}

func removeLeftovers(root *os.Root) {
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
		if strings.HasPrefix(e.Name(), hostFileName+tempInfix) && e.Type().IsRegular() {
			_ = root.Remove(e.Name())
		}
	}
}

func swap(root *os.Root, data []byte) error {
	temporary := hostFileName + tempInfix + rand.Text()
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("hosts: write the host file: %w", err)
	}
	defer root.Remove(temporary)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("hosts: write the host file: %w", err)
	}
	if err := root.Rename(temporary, hostFileName); err != nil {
		return fmt.Errorf("hosts: replace the host file: %w", err)
	}
	return nil
}
