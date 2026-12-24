package signalfile

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type tailed struct {
	content []byte
	written time.Time
	cut     int
}

func tail(path string) (tailed, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return tailed{}, nil
	}
	if err != nil {
		return tailed{}, unreadable(path, err)
	}
	if !info.Mode().IsRegular() {
		return tailed{}, notAFile(path)
	}
	file, err := os.OpenFile(path, os.O_RDONLY|nonBlocking, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return tailed{}, nil
	}
	if err != nil {
		return tailed{}, unreadable(path, err)
	}
	defer file.Close()
	if info, err = file.Stat(); err != nil {
		return tailed{}, unreadable(path, err)
	}
	if !info.Mode().IsRegular() {
		return tailed{}, notAFile(path)
	}
	from := max(info.Size()-window-1, 0)
	content, err := io.ReadAll(io.NewSectionReader(file, from, info.Size()-from))
	if err != nil {
		return tailed{}, unreadable(path, err)
	}
	read := tailed{content: content, written: info.ModTime()}
	if from > 0 {
		_, read.content, _ = bytes.Cut(content, []byte("\n"))
		if len(bytes.TrimSpace(read.content)) == 0 {
			read.cut = 1
		}
	}
	return read, nil
}

func notAFile(path string) error {
	return &domain.ValidationError{Field: "path", Reason: filepath.Base(path) + " is not a file"}
}

func unreadable(path string, err error) error {
	if cause, ok := errors.AsType[*fs.PathError](err); ok {
		err = cause.Err
	}
	return &domain.ValidationError{Field: "path", Reason: filepath.Base(path) + " cannot be read: " + err.Error()}
}
