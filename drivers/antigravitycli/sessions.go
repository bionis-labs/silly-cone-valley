package antigravitycli

import (
	"encoding/json/v2"
	"errors"
	"os"
	"sync"
)

type sessions struct {
	mu   sync.Mutex
	path string
}

func (t *sessions) lookup(session string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, _ := t.read()
	id, ok := all[session]
	return id, ok
}

func (t *sessions) remember(session, agy string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	all, err := t.read()
	if err != nil {
		all = map[string]string{}
	}
	all[session] = agy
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

func (t *sessions) read() (map[string]string, error) {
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
