//go:build windows

package cliupdater

import (
	"os"
	"syscall"
)

func groupAttrs() *syscall.SysProcAttr { return nil }

func killGroup(p *os.Process) { _ = p.Kill() }
