//go:build unix

package signalfile

import "syscall"

const nonBlocking = syscall.O_NONBLOCK
