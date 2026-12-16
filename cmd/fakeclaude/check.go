package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	checkEnv      = "SCV_FAKE_CLAUDE_CHECK"
	checkFileName = ".fake-claude-check"
)

func checkState() string {
	if home := os.Getenv("HOME"); home != "" {
		if raw, err := os.ReadFile(filepath.Join(home, checkFileName)); err == nil {
			return strings.TrimSpace(string(raw))
		}
	}
	return os.Getenv(checkEnv)
}

func inspectCommand(args []string) bool {
	switch {
	case len(args) == 1 && args[0] == "--version":
		printVersion(checkState())
		return true
	case len(args) >= 2 && args[0] == "-p" && args[len(args)-1] == "reply ok":
		printModelProbe(argAfter("--model"))
		return true
	case len(args) >= 2 && args[0] == "auth" && args[1] == "status":
		printAuthStatus(checkState(), !slices.Contains(args[2:], "--text"))
		return true
	}
	return false
}

func printVersion(state string) {
	switch state {
	case "old":
		fmt.Println("2.1.331 (Claude Code)")
	case "newer":
		fmt.Println("2.2.0 (Claude Code)")
	case "garbage":
		fmt.Println("this is not a version")
	case "hang":
		time.Sleep(time.Hour)
	case "slowhang":
		time.Sleep(600 * time.Millisecond)
		fmt.Println("2.1.332 (Claude Code)")
	case "versionfails":
		fmt.Fprintln(os.Stderr, "fake claude: cannot print its version")
		os.Exit(1)
	default:
		fmt.Println("2.1.332 (Claude Code)")
	}
}

func printAuthStatus(state string, asJSON bool) {
	switch {
	case state == "statushang" || state == "slowhang":
		time.Sleep(time.Hour)
	case state == "nostatus":
		fmt.Fprintln(os.Stderr, "error: unknown command 'auth'")
		os.Exit(1)
	case state == "statusempty":
		fmt.Println(`{"authMethod": "none"}`)
	case state == "statusgarbage":
		fmt.Println("status unavailable")
	case state == "unsigned" && asJSON:
		fmt.Println(`{"loggedIn": false, "authMethod": "none", "apiProvider": "firstParty", "analyticsDisabled": true, "projectsDirectory": "/fake/projects", "configDirectory": "/fake", "loginExpiresAt": null, "consoleProfileSignInOffered": true}`)
		os.Exit(1)
	case state == "unsigned":
		fmt.Println("Anthropic base URL: https://api.anthropic.com")
		fmt.Println("Not logged in. Run claude auth login to authenticate.")
		os.Exit(1)
	case asJSON:
		fmt.Println(`{"loggedIn": true, "authMethod": "claude.ai", "apiProvider": "firstParty", "analyticsDisabled": true, "projectsDirectory": "/fake/projects", "configDirectory": "/fake", "loginExpiresAt": "2099-01-01T00:00:00.000Z", "consoleProfileSignInOffered": true}`)
	default:
		fmt.Println("Logged in with claude.ai")
	}
}

func printModelProbe(model string) {
	if slices.Contains(strings.Split(os.Getenv("SCV_FAKE_MODELS_MISSING"), ","), model) {
		fmt.Println(`{"is_error":true,"api_error_status":404}`)
		return
	}
	fmt.Println(`{"is_error":false}`)
}
