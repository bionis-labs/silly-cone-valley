package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

const planPDF = `%PDF-1.4
1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj
2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj
3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 200]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj
4 0 obj<</Length 44>>stream
BT /F1 24 Tf 40 100 Td (Latency plan) Tj ET 
endstream endobj
5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj
trailer<</Root 1 0 R>>
%%EOF
`

func chartPNG() []byte {
	picture := image.NewRGBA(image.Rect(0, 0, 480, 240))
	for y := 0; y < 240; y++ {
		for x := 0; x < 480; x++ {
			picture.Set(x, y, color.RGBA{R: uint8(30 + x/4), G: uint8(80 + y/3), B: 200, A: 255})
		}
	}
	for x := 20; x < 460; x++ {
		picture.Set(x, 220-(x-20)*3/8, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		picture.Set(x, 221-(x-20)*3/8, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	}
	var out bytes.Buffer
	_ = png.Encode(&out, picture)
	return out.Bytes()
}

func (f *fake) shareDemoTurn() {
	f.init()
	dir, err := os.Getwd()
	if err != nil {
		f.text("share error: " + err.Error())
		f.result("share", true, "error")
		return
	}
	var rows strings.Builder
	rows.WriteString("run,median_ms,p95_ms\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&rows, "run %d,%d,%d\n", i, 40+i%7, 90+i%11)
	}
	report := `<!doctype html><html><head><meta charset="utf-8"><title>Report</title><style>body{font-family:system-ui;margin:1.5rem;color:#123}h1{margin:0 0 .5rem}.bar{height:14px;background:#2a6fdb;margin:.25rem 0}</style></head><body><h1>Latency report</h1><p id="note">Scripts run in this frame.</p><div class="bar" style="width:62%"></div><div class="bar" style="width:41%"></div><script>document.getElementById("note").textContent="Scripts run in this frame, and this line was written by one."</script></body></html>`
	files := []struct {
		name string
		data []byte
	}{
		{"chart.png", chartPNG()},
		{"latency.csv", []byte(rows.String())},
		{"report.html", []byte(report)},
		{"notes.md", []byte("# Notes\n\nThe fast path is **twice** as quick.\n\n| path | median | p95 |\n|:--|--:|--:|\n| fast | 41 ms | 93 ms |\n| slow | 88 ms | 190 ms |\n")},
		{"wide.png", chartPNG()},
		{"plan.pdf", []byte(planPDF)},
		{"trace.bin", bytes.Repeat([]byte{0, 1, 2, 3}, 2048)},
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if err := os.WriteFile(filepath.Join(dir, file.name), file.data, 0o644); err != nil {
			f.text("share error: " + err.Error())
			f.result("share", true, "error")
			return
		}
		paths = append(paths, file.name)
	}
	f.text("Here are the numbers.\n\n| Path | Median | p95 |\n|:--|--:|--:|\n| fast | 41 ms | 93 ms |\n| slow | 88 ms | 190 ms |\n\n![latency chart](chart.png)\n\nThe full set is in the share below.")
	arguments, err := json.Marshal(map[string]any{"title": "Latency results", "note": "Median and p95 over 60 runs.", "files": paths})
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
