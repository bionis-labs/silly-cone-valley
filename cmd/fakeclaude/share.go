package main

import (
	"encoding/json/v2"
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
