package main

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const logTail = 8 << 10

var engineError = regexp.MustCompile(`level=ERROR .*?error=("(?:[^"\\]|\\.)*"|\S+)`)

func startupText(err error, logPath string) string {
	text := err.Error()
	if reason := lastEngineError(logPath); reason != "" {
		text += "\n\n" + reason
	}
	return text + "\n\nThe engine log is at " + logPath + "."
}

func lastEngineError(logPath string) string {
	file, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Size() > logTail {
		if _, err := file.Seek(-logTail, io.SeekEnd); err != nil {
			return ""
		}
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return ""
	}
	return errorIn(string(data))
}

func errorIn(log string) string {
	lines := strings.Split(log, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		found := engineError.FindStringSubmatch(lines[i])
		if found == nil {
			continue
		}
		if unquoted, err := strconv.Unquote(found[1]); err == nil {
			return unquoted
		}
		return found[1]
	}
	return ""
}
