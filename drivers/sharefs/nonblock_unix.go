//go:build unix

package sharefs

import "syscall"

const nonBlocking = syscall.O_NONBLOCK
