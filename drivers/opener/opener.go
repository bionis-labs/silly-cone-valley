package opener

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

type Opener struct {
	command string
	args    []string
}

func New() *Opener {
	switch runtime.GOOS {
	case "darwin":
		return &Opener{command: "open"}
	case "windows":
		return &Opener{command: "rundll32", args: []string{"url.dll,FileProtocolHandler"}}
	}
	return &Opener{command: "xdg-open"}
}

func WithCommand(command string, args ...string) *Opener {
	return &Opener{command: command, args: args}
}

func (o *Opener) Open(ctx context.Context, address string) error {
	if !strings.HasPrefix(address, "https://") || strings.ContainsAny(address, " \t\r\n") {
		return errors.New("opener: only a plain https address is opened")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	binary, err := exec.LookPath(o.command)
	if err != nil {
		return fmt.Errorf("opener: %s is not installed: %w", o.command, err)
	}
	cmd := exec.Command(binary, append(append([]string(nil), o.args...), address)...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("opener: start %s: %w", o.command, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
