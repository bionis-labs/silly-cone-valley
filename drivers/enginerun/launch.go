package enginerun

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	protocolMajor = "1."
	startTimeout  = 15 * time.Second
	drainWait     = 45 * time.Second
	pollEvery     = 100 * time.Millisecond
	probeTimeout  = time.Second
)

type Launcher struct {
	Dir        Dir
	Executable string
	Args       []string
	Env        []string
	LogPath    string
	Logger     *slog.Logger

	FollowEvery time.Duration
}

func (l Launcher) Ensure(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	running, err := l.Dir.Running()
	if err != nil {
		return "", err
	}
	if running {
		url, err := l.adoptOrOutlast(ctx)
		if err != nil {
			return "", err
		}
		if url != "" {
			l.Logger.InfoContext(ctx, "adopted the running engine")
			return url, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := l.Dir.Clear(); err != nil {
		return "", err
	}
	exited, err := l.spawn()
	if err != nil {
		return "", err
	}
	return l.waitUntilReady(ctx, exited)
}

var ErrNoEngine = errors.New("enginerun: no engine is answering")

func (l Launcher) Current(ctx context.Context) (string, error) {
	if url, ok := l.adopt(ctx); ok {
		return url, nil
	}
	return "", ErrNoEngine
}

func (l Launcher) adoptOrOutlast(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, drainWait)
	defer cancel()
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		if url, ok := l.adopt(ctx); ok {
			return url, nil
		}
		running, err := l.Dir.Running()
		if err != nil || !running {
			return "", err
		}
		select {
		case <-ctx.Done():
			return "", errors.Join(fmt.Errorf("enginerun: the engine did not become ready, see %s", l.LogPath), context.Cause(ctx))
		case <-tick.C:
		}
	}
}

func (l Launcher) adopt(ctx context.Context) (string, bool) {
	info, token, err := l.Dir.Published(func(info Info) bool { return alive(ctx, info.Port) })
	if err != nil {
		return "", false
	}
	return addressOf(info.Port, token), true
}

func addressOf(port int, token string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/#t=%s", port, token)
}

func alive(ctx context.Context, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/api/v1/hello", port), nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var hello struct {
		Protocol string `json:"protocol"`
	}
	if resp.StatusCode != http.StatusOK || json.UnmarshalRead(resp.Body, &hello) != nil {
		return false
	}
	return strings.HasPrefix(hello.Protocol, protocolMajor)
}

func (l Launcher) spawn() (<-chan struct{}, error) {
	if err := os.MkdirAll(filepath.Dir(l.LogPath), 0o700); err != nil {
		return nil, fmt.Errorf("enginerun: create log folder: %w", err)
	}
	logFile, err := os.OpenFile(l.LogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("enginerun: open engine log: %w", err)
	}
	defer logFile.Close()

	cmd := exec.Command(l.Executable, l.Args...)
	cmd.Env = l.Env
	cmd.Stdout, cmd.Stderr = logFile, logFile
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("enginerun: start %s: %w", l.Executable, err)
	}
	l.Logger.Info("engine started", "pid", cmd.Process.Pid)
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	return exited, nil
}

func (l Launcher) waitUntilReady(ctx context.Context, exited <-chan struct{}) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		if url, ok := l.adopt(ctx); ok {
			return url, nil
		}
		select {
		case <-exited:
			running, err := l.Dir.Running()
			if err != nil || !running {
				return "", errors.Join(fmt.Errorf("enginerun: the engine exited before it was ready, see %s", l.LogPath), err)
			}
			exited = nil
		case <-ctx.Done():
			return "", errors.Join(fmt.Errorf("enginerun: the engine did not become ready, see %s", l.LogPath), context.Cause(ctx))
		case <-tick.C:
		}
	}
}
