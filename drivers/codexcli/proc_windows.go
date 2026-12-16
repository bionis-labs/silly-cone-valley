//go:build windows

package codexcli

import (
	"os"
	"syscall"
)

func groupAttrs() *syscall.SysProcAttr { return nil }

func killGroup(p *os.Process) { _ = p.Kill() }

func exitSignal(*os.ProcessState) string { return "" }
