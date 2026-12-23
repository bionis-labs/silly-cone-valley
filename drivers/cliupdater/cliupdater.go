package cliupdater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const (
	defaultLimit = 15 * time.Minute
	tailBytes    = 400
)

var colours = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

type Updater struct {
	env   []string
	dir   string
	limit time.Duration
}

func New(env []string, dir string) *Updater {
	return &Updater{env: env, dir: dir, limit: defaultLimit}
}

func (u *Updater) Update(ctx context.Context, binary string) error {
	out, err := os.CreateTemp("", "scv-cli-update-*")
	if err != nil {
		return fmt.Errorf("The update could not start: %w", err)
	}
	defer out.Close()
	defer os.Remove(out.Name())

	cmd := exec.Command(binary, "update")
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr, cmd.SysProcAttr = u.dir, u.env, out, out, groupAttrs()
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("The update could not start: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	limit := time.NewTimer(u.limit)
	defer limit.Stop()
	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		if said := tail(out); said != "" {
			return errors.New(said)
		}
		return err
	case <-limit.C:
		killGroup(cmd.Process)
		<-done
		return fmt.Errorf("The update did not finish in %.0f minutes.", u.limit.Minutes())
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func tail(out *os.File) string {
	info, err := out.Stat()
	if err != nil {
		return ""
	}
	start := max(0, info.Size()-tailBytes)
	text := make([]byte, info.Size()-start)
	n, _ := out.ReadAt(text, start)
	said := strings.Join(strings.Fields(strings.ToValidUTF8(colours.ReplaceAllString(string(text[:n]), ""), "")), " ")
	if start > 0 {
		return "…" + said
	}
	return said
}
