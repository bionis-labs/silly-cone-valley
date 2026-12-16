package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/drivers/loginshell"
	"github.com/bionis-labs/silly-cone-valley/frontend"
)

const (
	stopTimeout  = 30 * time.Second
	drainTimeout = 25 * time.Second
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("scvd stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	cfg = cfg.WithLoginEnvironment(os.Environ())
	dir, err := enginerun.Open(cfg.RunDir())
	if err != nil {
		return err
	}
	switch command(args) {
	case "serve":
		return serve(cfg, dir)
	case "open":
		return printAddress(dir)
	case "stop":
		return stop(dir)
	default:
		return fmt.Errorf("unknown command %q, use serve, open or stop", args[0])
	}
}

func command(args []string) string {
	if len(args) == 0 {
		return "serve"
	}
	return args[0]
}

const loginShellWait = 5 * time.Second

const loginShellOutput = 64 << 10

func serve(cfg config.Config, dir enginerun.Dir) error {
	loginPath := loginshell.New(loginshell.Options{Shell: os.Getenv("SHELL"), Current: os.Getenv("PATH"), Home: cfg.Home, Timeout: loginShellWait, MaxOutput: loginShellOutput}).Path()
	cfg = cfg.WithLoginPath(loginPath)
	if loginPath != "" {
		if err := os.Setenv("PATH", loginPath); err != nil {
			return fmt.Errorf("use the login path: %w", err)
		}
	}
	if err := checkGit(); err != nil {
		return err
	}
	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	lock, err := dir.Acquire()
	if errors.Is(err, enginerun.ErrLocked) {
		return errors.New("another engine is already running, use `scvd open` to get its address")
	}
	if err != nil {
		return err
	}
	defer lock.Release()

	b, err := bridges.New(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer b.Close()

	ui, err := frontend.Assets()
	if err != nil {
		return fmt.Errorf("load the frontend: %w", err)
	}
	token, err := newToken()
	if err != nil {
		return err
	}
	ln, err := dir.Listen(ctx, enginerun.PortChoice{Number: cfg.Port.Number, Remember: cfg.Port.Remember}, logger)
	if err != nil {
		return err
	}
	defer ln.Close()
	listenForPhones(ctx, b, ln, logger)
	if err := publish(ctx, dir, ln, token); err != nil {
		return err
	}
	defer dir.Clear()

	if err := b.Recover(ctx); err != nil {
		logger.ErrorContext(ctx, "some runs could not be recovered", "error", err)
	}
	logger.InfoContext(ctx, "engine listening", "addr", ln.Addr().String(), "version", httpapi.Version)
	serveErr := httpapi.Serve(ctx, ln, b.HTTPOptions(ui, token, logger))
	return errors.Join(serveErr, drain(ctx, b, logger))
}

func listenForPhones(ctx context.Context, b *bridges.Bridges, ln net.Listener, logger *slog.Logger) {
	scvd, err := os.Executable()
	if err == nil {
		err = b.Listening(ln.Addr().(*net.TCPAddr).Port, scvd)
	}
	if err != nil {
		logger.WarnContext(ctx, "phones cannot be paired with this engine", "error", err)
	}
}

func drain(ctx context.Context, b *bridges.Bridges, logger *slog.Logger) error {
	drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), drainTimeout)
	defer cancel()
	err := b.Drain(drainCtx)
	if err == nil {
		logger.InfoContext(ctx, "every session stopped")
	}
	return err
}

func publish(ctx context.Context, dir enginerun.Dir, ln net.Listener, token string) error {
	return dir.Publish(ctx, token, enginerun.Info{
		PID:       os.Getpid(),
		Port:      ln.Addr().(*net.TCPAddr).Port,
		Version:   httpapi.Version,
		StartedAt: time.Now().UTC(),
	})
}

func newToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate the launch token: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func printAddress(dir enginerun.Dir) error {
	info, token, err := dir.Published(nil)
	if err != nil {
		return err
	}
	fmt.Printf("http://127.0.0.1:%d/#t=%s\n", info.Port, token)
	return nil
}

func stop(dir enginerun.Dir) error {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	return dir.Stop(ctx)
}
