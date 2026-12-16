//go:build !windows

package loginshell_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/loginshell"
)

func fakeShell(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "zsh")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	return path
}

func options(shell string) loginshell.Options {
	return loginshell.Options{Shell: shell, Current: "/usr/bin:/bin", Home: "/Users/me", Timeout: 2 * time.Second, MaxOutput: 64 << 10}
}

func TestPath_TheLoginShellsPathWinsAndNoiseAroundItIsIgnored(t *testing.T) {
	shell := fakeShell(t, `echo "welcome to my shell"; printf '\n__SCV_PATH_BEGIN__/opt/homebrew/bin:/Users/me/.nvm/bin:/usr/bin__SCV_PATH_END__\n'; echo "bye"`)

	got := loginshell.New(options(shell)).Path()

	require.Equal(t, "/opt/homebrew/bin:/Users/me/.nvm/bin:/usr/bin", got)
}

func TestPath_TheShellIsAskedForOnlyItsPathWithAnInteractiveLoginAndNeverSeesOurStdin(t *testing.T) {
	record := filepath.Join(t.TempDir(), "args")
	shell := fakeShell(t, `echo "$@" > `+record+`; if read -r line; then echo got-stdin > `+record+`.stdin; fi; printf '__SCV_PATH_BEGIN__/usr/bin__SCV_PATH_END__'`)

	loginshell.New(options(shell)).Path()

	args, err := os.ReadFile(record)
	require.NoError(t, err)
	require.Contains(t, string(args), "-l -i -c")
	require.Contains(t, string(args), "$PATH")
	require.NoFileExists(t, record+".stdin")
}

func TestPath_ASlowShellIsGivenUpOnAndTheCurrentPathKeepsTheStandardFolders(t *testing.T) {
	shell := fakeShell(t, `sleep 30`)
	opts := options(shell)
	opts.Timeout = 300 * time.Millisecond
	started := time.Now()

	got := loginshell.New(opts).Path()

	require.Less(t, time.Since(started), 5*time.Second)
	require.Equal(t, "/usr/bin:/bin:/opt/homebrew/bin:/usr/local/bin:/Users/me/.local/bin", got)
}

func TestPath_JunkOutputAMissingShellAndARelativeShellFallBackTheSameWay(t *testing.T) {
	want := "/usr/bin:/bin:/opt/homebrew/bin:/usr/local/bin:/Users/me/.local/bin"
	for name, shell := range map[string]string{
		"no markers":          fakeShell(t, `echo "/opt/homebrew/bin:/usr/bin"`),
		"unterminated":        fakeShell(t, `printf '__SCV_PATH_BEGIN__/usr/bin'`),
		"empty value":         fakeShell(t, `printf '__SCV_PATH_BEGIN____SCV_PATH_END__'`),
		"relative only":       fakeShell(t, `printf '__SCV_PATH_BEGIN__bin:./tools__SCV_PATH_END__'`),
		"control bytes":       fakeShell(t, `printf '__SCV_PATH_BEGIN__/usr/bin\001/x__SCV_PATH_END__'`),
		"a shell that failed": fakeShell(t, `exit 3`),
		"missing":             filepath.Join(t.TempDir(), "nowhere", "zsh"),
		"not absolute":        "zsh",
		"unset":               "",
	} {
		require.Equal(t, want, loginshell.New(options(shell)).Path(), name)
	}
}

func TestPath_ARunawayAnswerIsCutAtTheCapAndSoIsRefused(t *testing.T) {
	shell := fakeShell(t, `printf '__SCV_PATH_BEGIN__'; head -c 200000 /dev/zero | tr '\0' 'a'; printf '__SCV_PATH_END__'`)
	opts := options(shell)
	opts.MaxOutput = 1024

	got := loginshell.New(opts).Path()

	require.Equal(t, "/usr/bin:/bin:/opt/homebrew/bin:/usr/local/bin:/Users/me/.local/bin", got)
}

func TestPath_StandardFoldersAreNotAddedTwiceAndAreOnlyAddedWhenTheShellFails(t *testing.T) {
	opts := options("")
	opts.Current = "/opt/homebrew/bin:/usr/bin"
	opts.Home = ""

	require.Equal(t, "/opt/homebrew/bin:/usr/bin:/usr/local/bin", loginshell.New(opts).Path())
}

func TestPath_IsAskedOnceAndRemembered(t *testing.T) {
	count := filepath.Join(t.TempDir(), "count")
	shell := fakeShell(t, `echo x >> `+count+`; printf '__SCV_PATH_BEGIN__/usr/bin__SCV_PATH_END__'`)
	resolver := loginshell.New(options(shell))

	for range 3 {
		require.Equal(t, "/usr/bin", resolver.Path())
	}

	asked, err := os.ReadFile(count)
	require.NoError(t, err)
	require.Equal(t, "x\n", string(asked))
}
