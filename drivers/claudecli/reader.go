package claudecli

import (
	"bufio"
	"bytes"
	"io"
)

const DefaultMaxLineBytes = 16 << 20

func readLines(r io.Reader, limit int, onLine func([]byte), onOversize func()) {
	br := bufio.NewReaderSize(r, 64<<10)
	var buf []byte
	skipping := false
	for {
		chunk, err := br.ReadSlice('\n')
		if !skipping {
			buf = append(buf, chunk...)
			if len(buf) > limit {
				skipping, buf = true, nil
				onOversize()
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if !skipping && len(bytes.TrimSpace(buf)) > 0 {
			onLine(bytes.Clone(bytes.TrimRight(buf, "\r\n")))
		}
		buf, skipping = buf[:0], false
		if err != nil {
			return
		}
	}
}
