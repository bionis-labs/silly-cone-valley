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

func tail(path string) ([]byte, time.Time, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, unreadable(path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, time.Time{}, notAFile(path)
	}
	file, err := os.OpenFile(path, os.O_RDONLY|nonBlocking, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, time.Time{}, nil
	}
	if err != nil {
		return nil, time.Time{}, unreadable(path, err)
	}
	defer file.Close()
	if info, err = file.Stat(); err != nil {
		return nil, time.Time{}, unreadable(path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, time.Time{}, notAFile(path)
	}
	from := max(info.Size()-window-1, 0)
	content, err := io.ReadAll(io.NewSectionReader(file, from, info.Size()-from))
	if err != nil {
		return nil, time.Time{}, unreadable(path, err)
	}
	if from > 0 {
		_, content, _ = bytes.Cut(content, []byte("\n"))
	}
	return content, info.ModTime(), nil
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
