package fakebin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const program = "github.com/bionis-labs/silly-cone-valley/cmd/fakeclaude"

func Build() (path string, cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "scv-fakeclaude-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path = filepath.Join(dir, name)
	if out, err := exec.Command("go", "build", "-o", path, program).CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("fakebin: build %s: %w\n%s", program, err, out)
	}
	return path, cleanup, nil
}
