//go:build !unix

package skillfs

import "io/fs"

const nonBlocking = 0

func linkCount(fs.FileInfo) uint64 { return 1 }
