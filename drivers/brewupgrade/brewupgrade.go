package brewupgrade

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	Cask      = "bionis-labs/tap/silly-cone-valley"
	tailBytes = 400
	waitDelay = 10 * time.Second
)

var locations = []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"}

type Brew struct{ binary string }

func New() *Brew {
	for _, path := range locations {
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return &Brew{binary: path}
		}
	}
	return &Brew{}
}

func (b *Brew) Upgrade(ctx context.Context) error {
	if b.binary == "" {
		return errors.New("Homebrew was not found on this computer")
	}
	cmd := exec.CommandContext(ctx, b.binary, "upgrade", "--cask", Cask)
	cmd.WaitDelay = waitDelay
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("brew upgrade failed: %s", tail(out))
	}
	return nil
}

func tail(out []byte) string {
	text := strings.ToValidUTF8(strings.TrimSpace(string(out)), "")
	if len(text) > tailBytes {
		text = "…" + strings.ToValidUTF8(text[len(text)-tailBytes:], "")
	}
	return strings.Join(strings.Fields(text), " ")
}
