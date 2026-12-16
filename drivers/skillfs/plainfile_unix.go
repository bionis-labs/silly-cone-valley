//go:build unix

package skillfs

import (
	"io/fs"
	"syscall"
)

const nonBlocking = syscall.O_NONBLOCK

func linkCount(info fs.FileInfo) uint64 {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(stat.Nlink)
	}
	return 1
}
