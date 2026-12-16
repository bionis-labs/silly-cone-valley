//go:build unix

package workspacefs

import "syscall"

const nonBlocking = syscall.O_NONBLOCK
