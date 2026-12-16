//go:build darwin

package desktop

// #cgo LDFLAGS: -framework AppKit
// #include "cursor_darwin.h"
import "C"

func showArrowCursor() { C.scvShowArrowCursor() }
