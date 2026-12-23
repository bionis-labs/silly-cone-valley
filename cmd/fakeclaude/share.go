package main

import (
	"bytes"
	"encoding/json/v2"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

func (f *fake) shareTurn() {
	f.init()
	dir, err := os.Getwd()
	if err != nil {
		f.text("share error: " + err.Error())
		f.result("share", true, "error")
		return
	}
	files := []struct {
		name string
		data []byte
	}{
		{"shot.png", append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 0, 13, 'I', 'H', 'D', 'R')},
		{"notes.md", []byte("# Notes\n\n| a | b |\n|---|---|\n| 1 | 2 |\n")},
		{"report.html", []byte("<!doctype html><title>Report</title><script>document.title = 'ran'</script>")},
		{"data.bin", []byte{0, 1, 2, 3}},
	}
	paths := make([]string, 0, len(files))
	for i, file := range files {
		path := filepath.Join(dir, file.name)
		if err := os.WriteFile(path, file.data, 0o644); err != nil {
			f.text("share error: " + err.Error())
			f.result("share", true, "error")
			return
		}
		if i%2 == 0 {
			path = file.name
		}
		paths = append(paths, path)
	}
	arguments, err := json.Marshal(map[string]any{"title": "Results", "note": "Four files from this run.", "files": paths})
	if err != nil {
		f.text("share error: " + err.Error())
		f.result("share", true, "error")
		return
	}
	reply, err := callGateway("owner_share", string(arguments))
	if err != nil {
		reply = "gateway error: " + err.Error()
	}
	f.text(reply)
	f.result("shared", false, "completed")
}

func greyPNG(shade uint8) []byte {
	picture := image.NewGray(image.Rect(0, 0, 320, 200))
	for i := range picture.Pix {
		picture.Pix[i] = shade
	}
	var out bytes.Buffer
	_ = png.Encode(&out, picture)
	return out.Bytes()
}

func (f *fake) sharePairTurn() {
	f.init()
	for name, shade := range map[string]uint8{"before.png": 40, "after.png": 210} {
		if err := os.WriteFile(name, greyPNG(shade), 0o644); err != nil {
			f.text("share error: " + err.Error())
			f.result("share", true, "error")
			return
		}
	}
	for _, arguments := range []string{
		`{"title":"Settings","pairs":[{"label":"Settings, dark","before":"before.png","after":"after.png"}]}`,
		`{"title":"Half","pairs":[{"label":"Settings, dark","before":"before.png"}]}`,
	} {
		reply, err := callGateway("owner_share", arguments)
		if err != nil {
			reply = "gateway error: " + err.Error()
		}
		f.text(reply)
	}
	f.result("shared", false, "completed")
}
