//go:build windows

package claudecli

import (
	"os"
	"syscall"
)

func groupAttrs() *syscall.SysProcAttr { return nil }

func killGroup(p *os.Process) { _ = p.Kill() }

func termPID(pid int) { killPID(pid) }

func killPID(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

func exitSignal(*os.ProcessState) string { return "" }
