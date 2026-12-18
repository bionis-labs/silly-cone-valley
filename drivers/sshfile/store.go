package sshfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	maxFileBytes = 1 << 20
	sshFolder    = ".ssh"
	keysFile     = "authorized_keys"
	keysTemp     = "authorized_keys.scv-new"
	looseBits    = 0o022
)

var ErrTooLarge error = &domain.ConflictError{Reason: "~/.ssh/authorized_keys is over 1 MiB, so the app leaves it alone"}

type ErrLinkedPath struct{ Path string }

func (e *ErrLinkedPath) Error() string { return e.reason() }

func (e *ErrLinkedPath) Unwrap() error { return &domain.ConflictError{Reason: e.reason()} }

func (e *ErrLinkedPath) reason() string {
	return e.Path + " is a link or a special file, so the app leaves it alone; add the line from the card to ~/.ssh/authorized_keys by hand"
}

type ErrLooseMode struct {
	Path string
	Mode fs.FileMode
}

func (e *ErrLooseMode) Error() string { return e.reason() }

func (e *ErrLooseMode) Unwrap() error { return &domain.ConflictError{Reason: e.reason()} }

func (e *ErrLooseMode) reason() string {
	return fmt.Sprintf("%s has mode %04o and group or others can write it, so sshd would ignore the key; run chmod go-w on it and try again", e.Path, e.Mode.Perm())
}

func Path(home string) string { return filepath.Join(home, sshFolder, keysFile) }

type Store struct{ home string }

func New(home string) *Store { return &Store{home: home} }

func (s *Store) Append(ctx context.Context, line string, blob string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	line = strings.TrimSuffix(line, "\n")
	if line == "" || strings.ContainsAny(line, "\r\n") {
		return false, &domain.ValidationError{Field: "line", Reason: "must be one line"}
	}
	home, err := os.OpenRoot(s.home)
	if err != nil {
		return false, fmt.Errorf("sshfile: open the home folder: %w", err)
	}
	defer home.Close()
	folder := filepath.Join(s.home, sshFolder)
	if err := s.prepareFolder(home, folder); err != nil {
		return false, err
	}
	ssh, err := home.OpenRoot(sshFolder)
	if err != nil {
		return false, fmt.Errorf("sshfile: open %s: %w", folder, err)
	}
	defer ssh.Close()
	path := filepath.Join(folder, keysFile)
	existing, err := readKeys(ssh, path)
	if err != nil {
		return false, err
	}
	if holdsBlob(existing, blob) {
		return false, nil
	}
	var add bytes.Buffer
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		add.WriteByte('\n')
	}
	add.WriteString(line)
	add.WriteByte('\n')
	opened, err := ssh.OpenFile(keysFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return false, fmt.Errorf("sshfile: open %s: %w", path, err)
	}
	_, writeErr := opened.Write(add.Bytes())
	if writeErr == nil {
		writeErr = opened.Sync()
	}
	if err := errors.Join(writeErr, opened.Close()); err != nil {
		return false, fmt.Errorf("sshfile: write %s: %w", path, err)
	}
	return true, nil
}

func (s *Store) Lines(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	home, ssh, err := s.openExisting()
	if err != nil || ssh == nil {
		return nil, err
	}
	defer home.Close()
	defer ssh.Close()
	data, err := readKeys(ssh, Path(s.home))
	if err != nil {
		return nil, err
	}
	return strings.Split(string(data), "\n"), nil
}

func (s *Store) openExisting() (*os.Root, *os.Root, error) {
	home, err := os.OpenRoot(s.home)
	if err != nil {
		return nil, nil, fmt.Errorf("sshfile: open the home folder: %w", err)
	}
	folder := filepath.Join(s.home, sshFolder)
	info, err := home.Lstat(sshFolder)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil, errors.Join(nil, home.Close())
	case err != nil:
		return nil, nil, errors.Join(fmt.Errorf("sshfile: look at %s: %w", folder, err), home.Close())
	case !info.IsDir():
		return nil, nil, errors.Join(&ErrLinkedPath{Path: folder}, home.Close())
	}
	ssh, err := home.OpenRoot(sshFolder)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("sshfile: open %s: %w", folder, err), home.Close())
	}
	return home, ssh, nil
}

func (s *Store) Remove(ctx context.Context, drop func(line string) bool) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	home, ssh, err := s.openExisting()
	if err != nil || ssh == nil {
		return 0, err
	}
	defer home.Close()
	defer ssh.Close()
	path := Path(s.home)
	data, err := readKeys(ssh, path)
	if err != nil {
		return 0, err
	}
	var kept []string
	removed := 0
	for line := range strings.SplitSeq(string(data), "\n") {
		if drop(line) {
			removed++
			continue
		}
		kept = append(kept, line)
	}
	if removed == 0 {
		return 0, nil
	}
	info, err := ssh.Lstat(keysFile)
	if err != nil {
		return 0, fmt.Errorf("sshfile: look at %s: %w", path, err)
	}
	if err := replaceKeys(ssh, path, []byte(strings.Join(kept, "\n")), info.Mode().Perm()); err != nil {
		return 0, err
	}
	return removed, nil
}

func replaceKeys(ssh *os.Root, path string, content []byte, mode fs.FileMode) error {
	opened, err := ssh.OpenFile(keysTemp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("sshfile: open a new copy of %s: %w", path, err)
	}
	_, writeErr := opened.Write(content)
	if writeErr == nil {
		writeErr = opened.Chmod(mode)
	}
	if writeErr == nil {
		writeErr = opened.Sync()
	}
	if err := errors.Join(writeErr, opened.Close()); err != nil {
		return errors.Join(fmt.Errorf("sshfile: write a new copy of %s: %w", path, err), ssh.Remove(keysTemp))
	}
	if err := ssh.Rename(keysTemp, keysFile); err != nil {
		return errors.Join(fmt.Errorf("sshfile: replace %s: %w", path, err), ssh.Remove(keysTemp))
	}
	return nil
}

func (s *Store) prepareFolder(home *os.Root, folder string) error {
	info, err := home.Lstat(sshFolder)
	if errors.Is(err, fs.ErrNotExist) {
		if err := home.Mkdir(sshFolder, 0o700); err != nil {
			return fmt.Errorf("sshfile: make %s: %w", folder, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("sshfile: look at %s: %w", folder, err)
	}
	if !info.IsDir() {
		return &ErrLinkedPath{Path: folder}
	}
	return refuseLoose(folder, info)
}

func readKeys(ssh *os.Root, path string) ([]byte, error) {
	info, err := ssh.Lstat(keysFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sshfile: look at %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, &ErrLinkedPath{Path: path}
	}
	if err := refuseLoose(path, info); err != nil {
		return nil, err
	}
	if info.Size() > maxFileBytes {
		return nil, ErrTooLarge
	}
	opened, err := ssh.Open(keysFile)
	if err != nil {
		return nil, fmt.Errorf("sshfile: open %s: %w", path, err)
	}
	defer opened.Close()
	data, err := io.ReadAll(io.LimitReader(opened, maxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("sshfile: read %s: %w", path, err)
	}
	if len(data) > maxFileBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

func refuseLoose(path string, info fs.FileInfo) error {
	if info.Mode().Perm()&looseBits != 0 {
		return &ErrLooseMode{Path: path, Mode: info.Mode().Perm()}
	}
	return nil
}

func holdsBlob(data []byte, blob string) bool {
	if blob == "" {
		return false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for field := range strings.FieldsSeq(line) {
			if field == blob {
				return true
			}
		}
	}
	return false
}
