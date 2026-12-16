package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func checkGit() error {
	out, err := exec.Command("git", "--version").CombinedOutput()
	return gitProblem(string(out), err)
}

func gitProblem(output string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, exec.ErrNotFound):
		return errors.New("git is not installed. Install Git, then open the app again")
	case strings.Contains(output, "xcode-select") || strings.Contains(output, "developer tools"):
		return errors.New("git needs Apple's command line developer tools. Install them from the window macOS just showed, then open the app again")
	default:
		return fmt.Errorf("git does not run on this Mac: %s", strings.TrimSpace(output))
	}
}
