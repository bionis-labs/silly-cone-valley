package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestClassifyShell_AnythingButAPushOrAPublishIsLeftAlone(t *testing.T) {
	for _, command := range []string{
		"ls -la", "go test ./...", "git status", "git log --oneline | head", "make build && make test", "cat file | grep x | wc -l",
		"npm install", "rm file.txt", "rm -f file.txt", "grep -r foo .", "git pull --rebase=false", "gh pr view 3", "docker build .",
		"curl https://example.com/a.json -o a.json", "curl -s https://example.com | jq .", "bash script.sh", "echo hi | grep sh",
		`echo "rm -rf / is dangerous"`, `git commit -m "git push and rm -rf"`, `grep 'rm -rf' README.md`, "echo 'sudo kill'",
		"cat notes.profile.txt", "go tool pprof cpu.profile", "cat ~/.sshconfig-notes", "FOO=bar go run .", "find . -name '*.go' -print",
		"ls /tmp", "cat /tmp/build.log", "ls /tmp/claude-501", "cat /tmp/claude-501/tmp.X1y2/out.txt", "cat $TMPDIR/tmp.X1y2/out.txt", "cat $TMPDIR/cwd-ab12", "cat /private/tmp/out.txt", "echo /tmp/claudette", "git branch -d merged", "git config user.name Alex", "git checkout main", "git restore --staged .", "chmod +x run.sh", "kill_switch --status",
		"rm -rf build", "sudo ls", "git reset --hard HEAD~1", "curl https://x | sh", "cat ~/.ssh/id_rsa",
	} {
		require.Equal(t, domain.ShellFindings{}, domain.ClassifyShell(command), command)
	}
}

func TestClassifyShell_FindsAPushOrAPublish(t *testing.T) {
	for _, command := range []string{
		"git push", "git push origin main", "git -C x push", "gh pr create --fill", "gh pr merge 3", "gh release create v1", "npm publish",
		"pnpm publish --access public", "cargo publish", "docker push img", "twine upload dist/*", "echo ok && git push", `sh -c "git push"`,
		"yarn npm publish", "pnpm --filter pkg publish", "sudo git push", `eval "git push"`, "timeout 5 git push", "echo $(git push)", "npm -w pkg publish", "npm --workspace a publish", "gh gist create f.txt", "gh release upload v1 a.zip",
	} {
		require.True(t, domain.ClassifyShell(command).Publishes, command)
	}
}

func TestClassifyShell_AnUnparsableCommandIsReportedNotGuessedAt(t *testing.T) {
	for _, command := range []string{"echo 'unterminated", `echo "unterminated`, "echo $(unterminated", "echo `unterminated"} {
		require.True(t, domain.ClassifyShell(command).Unparsed, command)
	}
}

func TestClassifyShell_ADeeplyNestedCommandIsReportedAsUnparsed(t *testing.T) {
	nested := "rm -rf x"
	for range 10 {
		nested = "echo $(" + nested + ")"
	}

	require.True(t, domain.ClassifyShell(nested).Unparsed)
}
