package signalfile

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	window     = 5 << 20
	readmeName = "README.md"
	folderMode = 0o700
)

//go:embed README.signals.md
var readme []byte

type Reader struct {
	signals string
	copies  string
}

func New(signals, copies string) *Reader { return &Reader{signals: signals, copies: copies} }

func (r *Reader) Prepare() error {
	if err := errors.Join(os.RemoveAll(r.copies), os.MkdirAll(r.signals, folderMode)); err != nil {
		return fmt.Errorf("signalfile: prepare: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(r.signals, readmeName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("signalfile: write the readme: %w", err)
	}
	_, err = file.Write(bytes.ReplaceAll(readme, []byte("{signals}"), []byte(r.signals)))
	return errors.Join(err, file.Close())
}

func (r *Reader) Measure(ctx context.Context, path string, rules []domain.ScheduleRule, now time.Time) (domain.ScheduleReading, error) {
	if err := ctx.Err(); err != nil {
		return domain.ScheduleReading{}, err
	}
	source, err := tail(path)
	if err != nil {
		return domain.ScheduleReading{}, err
	}
	copied, err := r.copy(source.content)
	if err != nil {
		return domain.ScheduleReading{}, fmt.Errorf("signalfile: copy: %w", err)
	}
	defer os.Remove(copied)
	return measure(ctx, copied, rules, source, now)
}

func (r *Reader) copy(content []byte) (string, error) {
	if err := os.MkdirAll(r.copies, folderMode); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(r.copies, "*.jsonl")
	if err != nil {
		return "", err
	}
	_, err = file.Write(content)
	if err = errors.Join(err, file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(file.Name()))
	}
	return file.Name(), nil
}

func ruleField(index int, name string) string {
	return "rules[" + strconv.Itoa(index) + "]." + name
}
