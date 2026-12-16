package skillfs

import (
	"embed"
	"io/fs"
)

//go:embed skills/*/*
var embedded embed.FS

func Shipped() fs.FS {
	sub, err := fs.Sub(embedded, "skills")
	if err != nil {
		panic(err)
	}
	return sub
}
