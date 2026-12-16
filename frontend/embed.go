package frontend

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

func Assets() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
