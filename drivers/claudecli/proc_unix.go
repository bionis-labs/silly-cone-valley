//go:build !windows

package claudecli

import (
	"os"
	"syscall"
)

func groupAttrs() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func killGroup(p *os.Process) { _ = syscall.Kill(-p.Pid, syscall.SIGKILL) }

func termPID(pid int) { _ = syscall.Kill(pid, syscall.SIGTERM) }

func killPID(pid int) { _ = syscall.Kill(pid, syscall.SIGKILL) }

func exitSignal(state *os.ProcessState) string {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return status.Signal().String()
	}
	return ""
}
