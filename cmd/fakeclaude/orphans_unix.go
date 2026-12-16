//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const (
	announceOrphan = `printf %s $$ > orphan.pid.tmp && mv orphan.pid.tmp orphan.pid; `
	politeOrphan   = `trap 'echo terminated > terminated.txt; exit 0' TERM; ` + announceOrphan + `while :; do sleep 30 & wait $!; done`
	stubbornOrphan = `trap '' TERM; ` + announceOrphan + `while :; do sleep 30 & wait $!; done`
	orphanWait     = 10 * time.Second
)

func (f *fake) orphanTurn() { f.spawnOrphan(exec.Command("sleep", "31337"), false) }

func (f *fake) politeOrphanTurn() { f.spawnOrphan(exec.Command("sh", "-c", politeOrphan), true) }

func (f *fake) stubbornOrphanTurn() { f.spawnOrphan(exec.Command("sh", "-c", stubbornOrphan), true) }

func (f *fake) spawnOrphan(cmd *exec.Cmd, announcesItself bool) {
	f.init()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	dir, _ := os.Getwd()
	pidFile := filepath.Join(dir, "orphan.pid")
	if err := cmd.Start(); err == nil {
		if !announcesItself {
			_ = os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
		}
		for deadline := time.Now().Add(orphanWait); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(pidFile); err == nil {
				break
			}
		}
	}
	f.result("spawned", false, "completed")
}
