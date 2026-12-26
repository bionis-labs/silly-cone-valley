//go:build darwin

package desktop

// #cgo LDFLAGS: -framework AppKit -framework WebKit
// #include "newwindow_darwin.h"
import "C"

func init() { C.scvDropNewWindowMenuItems() }
