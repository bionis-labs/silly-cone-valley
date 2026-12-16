package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/desktop"
	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
	"github.com/bionis-labs/silly-cone-valley/drivers/shellnotify"
)

const (
	engineBinary = "scvd"
	drainTimeout = 30 * time.Second
)

func main() {
	logPath, err := run()
	if err != nil {
		slog.Error("scv stopped", "error", err)
		desktop.Alert("Silly-Cone Valley could not start", startupText(err, logPath))
		os.Exit(1)
	}
}

func run() (string, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return "", err
	}
	logPath := filepath.Join(cfg.LogsDir(), "engine.log")
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	exe, err := os.Executable()
	if err != nil {
		return logPath, fmt.Errorf("find the app binary: %w", err)
	}
	dir, err := enginerun.Open(cfg.RunDir())
	if err != nil {
		return logPath, err
	}
	wired := newShell(cfg, dir, filepath.Join(filepath.Dir(exe), engineBinary), logger)
	return logPath, desktop.Run(wired.options)
}

type shell struct {
	launcher enginerun.Launcher
	options  desktop.Options
}

func newShell(cfg config.Config, dir enginerun.Dir, executable string, logger *slog.Logger) shell {
	launcher := enginerun.Launcher{
		Dir:        dir,
		Executable: executable,
		Env:        os.Environ(),
		LogPath:    filepath.Join(cfg.LogsDir(), "engine.log"),
		Logger:     logger,
	}
	watcher := shellnotify.Watcher{Find: launcher.Current, Log: logger, Now: time.Now}
	return shell{launcher: launcher, options: desktop.Options{
		Name:    "Silly-Cone Valley",
		Connect: launcher.Ensure,
		Follow:  launcher.Follow,
		Watch: func(ctx context.Context, shell desktop.Shell) {
			watcher.Shell = shell
			watcher.Run(ctx)
		},
		Quit:   func() { drain(dir, logger) },
		Logger: logger,
	}}
}

func drain(dir enginerun.Dir, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), drainTimeout)
	defer cancel()
	if err := dir.Stop(ctx); err != nil {
		logger.Warn("could not drain the engine on quit", "error", err)
		return
	}
	logger.Info("engine drained")
}
