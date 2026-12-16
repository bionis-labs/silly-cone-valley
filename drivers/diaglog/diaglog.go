package diaglog

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type entry struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail"`
	Raw    string    `json:"raw"`
}

type Log struct {
	mu   sync.Mutex
	path string
	left int
}

func New(path string, keep int) (*Log, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, fmt.Errorf("diaglog: %q is not a clean absolute path", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("diaglog: create the folder: %w", err)
	}
	left := keep
	if existing, err := os.ReadFile(path); err == nil {
		left -= bytes.Count(existing, []byte{'\n'})
	}
	return &Log{path: path, left: left}, nil
}

func (l *Log) Record(kind, detail, raw string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.left <= 0 {
		return nil
	}
	line, err := json.Marshal(entry{At: time.Now().UTC(), Kind: kind, Detail: detail, Raw: raw})
	if err != nil {
		return fmt.Errorf("diaglog: encode: %w", err)
	}
	file, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("diaglog: open: %w", err)
	}
	_, writeErr := file.Write(append(line, '\n'))
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return fmt.Errorf("diaglog: write: %w", errors.Join(writeErr, closeErr))
	}
	l.left--
	return nil
}
