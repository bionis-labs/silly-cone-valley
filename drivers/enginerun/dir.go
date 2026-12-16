package enginerun

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrLocked = errors.New("enginerun: another engine holds the lock")

var ErrNotRunning = errors.New("enginerun: no engine is running")

type Info struct {
	PID       int       `json:"pid"`
	Port      int       `json:"port"`
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
}

type Dir struct{ path string }

func Open(path string) (Dir, error) {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return Dir{}, fmt.Errorf("enginerun: create %s: %w", path, err)
	}
	return Dir{path: path}, nil
}

func (d Dir) file(name string) string { return filepath.Join(d.path, name) }

func (d Dir) WriteInfo(info Info) error {
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("enginerun: encode engine info: %w", err)
	}
	return d.writeAtomic("engine.json", data)
}

func (d Dir) ReadInfo() (Info, error) {
	data, err := os.ReadFile(d.file("engine.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Info{}, ErrNotRunning
	}
	if err != nil {
		return Info{}, fmt.Errorf("enginerun: read engine info: %w", err)
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return Info{}, fmt.Errorf("enginerun: decode engine info: %w", err)
	}
	return info, nil
}

func (d Dir) WriteToken(token string) error {
	return d.writeAtomic("ui-token", []byte(token))
}

func (d Dir) ReadToken() (string, error) {
	data, err := os.ReadFile(d.file("ui-token"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotRunning
	}
	if err != nil {
		return "", fmt.Errorf("enginerun: read token: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

func (d Dir) Published(vouch func(Info) bool) (Info, string, error) {
	running, err := d.Running()
	if err != nil {
		return Info{}, "", err
	}
	if !running {
		return Info{}, "", ErrNotRunning
	}
	info, err := d.ReadInfo()
	if err != nil {
		return Info{}, "", err
	}
	if vouch != nil && !vouch(info) {
		return Info{}, "", ErrNotRunning
	}
	token, err := d.ReadToken()
	if err != nil {
		return Info{}, "", err
	}
	again, err := d.ReadInfo()
	if err != nil {
		return Info{}, "", err
	}
	if again.PID != info.PID || again.Port != info.Port {
		return Info{}, "", ErrNotRunning
	}
	return info, token, nil
}

func (d Dir) Clear() error {
	var errs []error
	for _, name := range []string{"engine.json", "ui-token"} {
		if err := os.Remove(d.file(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("enginerun: remove %s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

func (d Dir) writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(d.path, name+".*")
	if err != nil {
		return fmt.Errorf("enginerun: write %s: %w", name, err)
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("enginerun: protect %s: %w", name, err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("enginerun: write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("enginerun: write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), d.file(name)); err != nil {
		return fmt.Errorf("enginerun: publish %s: %w", name, err)
	}
	return nil
}

type Lock struct{ file *os.File }

func (d Dir) Lock() (*Lock, error) {
	f, err := os.OpenFile(d.file("engine.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("enginerun: open lock: %w", err)
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, err
	}
	return &Lock{file: f}, nil
}

const (
	lockRetries    = 8
	lockRetryEvery = 25 * time.Millisecond
)

func (d Dir) Acquire() (*Lock, error) {
	var lock *Lock
	var err error
	for attempt := 0; ; attempt++ {
		if lock, err = d.Lock(); !errors.Is(err, ErrLocked) || attempt == lockRetries {
			break
		}
		time.Sleep(lockRetryEvery)
	}
	if err != nil {
		return nil, err
	}
	if err := d.Clear(); err != nil {
		return nil, errors.Join(err, lock.Release())
	}
	return lock, nil
}

func (d Dir) Publish(ctx context.Context, token string, info Info) error {
	if err := d.WriteToken(token); err != nil {
		return err
	}
	if err := d.WriteInfo(info); err != nil {
		return err
	}
	context.AfterFunc(ctx, func() { _ = d.Clear() })
	return nil
}

func (d Dir) Running() (bool, error) {
	lock, err := d.Lock()
	if errors.Is(err, ErrLocked) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, lock.Release()
}

func (l *Lock) Release() error {
	unlockFile(l.file)
	return l.file.Close()
}
