//go:build darwin

package desktop

// #cgo LDFLAGS: -framework AppKit
// #include "escape_darwin.h"
import "C"

func init() { C.scvKeepPanelOnEscape() }
