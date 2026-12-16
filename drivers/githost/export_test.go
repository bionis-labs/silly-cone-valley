package githost

import "github.com/bionis-labs/silly-cone-valley/domain"

func CompareURL(remote string, base, branch domain.Branch) string {
	return compareURL(remote, base, branch)
}

func Redacted(text string) string { return redacted(text) }
