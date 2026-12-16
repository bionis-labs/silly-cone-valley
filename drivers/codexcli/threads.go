package codexcli

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type threads struct {
	mu   sync.Mutex
	path string
}

func (t *threads) lookup(session string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, _ := t.read()
	id, ok := all[session]
	return id, ok
}

func (t *threads) remember(session, thread string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, err := t.read()
	if err != nil {
		all = map[string]string{}
	}
	all[session] = thread
	body, err := json.Marshal(all)
	if err != nil {
		return err
	}
	tmp := t.path + ".tmp"
	if err := os.WriteFile(tmp, body, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, t.path)
}

func (t *threads) read() (map[string]string, error) {
	body, err := os.ReadFile(t.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	all := map[string]string{}
	if err := json.Unmarshal(body, &all); err != nil {
		return nil, err
	}
	return all, nil
}

func prepareHome(home, authFrom string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	link := filepath.Join(home, "auth.json")
	if _, err := os.Lstat(link); err == nil {
		return nil
	}
	if authFrom == "" {
		return nil
	}
	source := filepath.Join(authFrom, "auth.json")
	if _, err := os.Stat(source); err != nil {
		return nil
	}
	return os.Symlink(source, link)
}
