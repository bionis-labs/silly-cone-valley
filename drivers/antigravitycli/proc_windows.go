//go:build windows

package antigravitycli

import (
	"os"
	"syscall"
)

func groupAttrs() *syscall.SysProcAttr { return nil }

func killGroup(p *os.Process) { _ = p.Kill() }

func exitSignal(*os.ProcessState) string { return "" }
