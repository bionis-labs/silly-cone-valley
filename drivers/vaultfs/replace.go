package vaultfs

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

const reasonNotPlain = "This record is a link or not a plain file, so it cannot be edited here."

var beforeRename = func() {}

var errNotTheEdit = errors.New("the text read back differs")

func (v *Vault) Replace(ctx context.Context, id domain.RecordID, baseHash string, edit records.Replacement) (records.Replaced, error) {
	if err := ctx.Err(); err != nil {
		return records.Replaced{}, err
	}
	if _, err := domain.ParseRecordID(id.String()); err != nil {
		return records.Replaced{}, err
	}
	if first, _, _ := strings.Cut(id.Path(), "/"); v.blocked[first].problem != "" {
		return records.Replaced{}, &records.ReadOnlyError{Reason: v.blocked[first].problem}
	}
	v.edits.Lock()
	defer v.edits.Unlock()
	if err := v.commitDirty(ctx, id.Path()); err != nil {
		return records.Replaced{}, fmt.Errorf("%w: the record has a change that git could not take yet: %w", records.ErrBusy, err)
	}
	name := filepath.FromSlash(id.Path())
	data, info, err := v.unchanged(id, name, baseHash)
	if err != nil {
		return records.Replaced{}, err
	}
	current, legacy, err := decode(id, data)
	switch {
	case err != nil:
		return records.Replaced{}, &records.ReadOnlyError{Reason: records.ReasonUnreadable}
	case legacy:
		return records.Replaced{}, &records.ReadOnlyError{Reason: records.ReasonLegacy}
	}
	want, err := current.WithEdit(edit.Title, edit.Body, edit.Updated.Truncate(time.Second))
	if err != nil {
		return records.Replaced{}, err
	}
	written, err := rewrite(data, want.Front().Title, want.Body(), want.Front().Updated)
	if err != nil {
		return records.Replaced{}, err
	}
	if got, _, err := decode(id, written); err != nil || got != want {
		return records.Replaced{}, fmt.Errorf("vaultfs: the rewritten %s does not read back as the edit: %w", id, errors.Join(err, errNotTheEdit))
	}
	v.git.claims.take(id.Path())
	if err := v.swap(id, name, written, info.Mode().Perm(), baseHash); err != nil {
		v.git.claims.drop(id.Path())
		return records.Replaced{}, err
	}
	return records.Replaced{Record: want, Hash: contentHash(written)}, nil
}

func (v *Vault) unchanged(id domain.RecordID, name, baseHash string) ([]byte, fs.FileInfo, error) {
	listed, err := v.root.Lstat(name)
	if err != nil {
		return nil, nil, missing(err)
	}
	if !listed.Mode().IsRegular() {
		return nil, nil, &records.ReadOnlyError{Reason: reasonNotPlain}
	}
	data, info, err := readRegular(v.root, name, listed)
	switch {
	case errors.Is(err, errTooLarge):
		return nil, nil, &records.ReadOnlyError{Reason: records.ReasonUnreadable}
	case err != nil:
		return nil, nil, err
	}
	if hash := contentHash(data); hash != baseHash {
		record, _, decodeErr := decode(id, data)
		return nil, nil, &records.EditConflict{Hash: hash, Record: record, Readable: decodeErr == nil}
	}
	return data, info, nil
}

func (v *Vault) swap(id domain.RecordID, name string, data []byte, perm fs.FileMode, baseHash string) error {
	temporary := filepath.Join(filepath.Dir(name), ".tmp-"+rand.Text())
	file, err := v.root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("vaultfs: write %s: %w", id, err)
	}
	defer v.root.Remove(temporary)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return fmt.Errorf("vaultfs: write %s: %w", id, err)
	}
	beforeRename()
	if _, _, err := v.unchanged(id, name, baseHash); err != nil {
		return err
	}
	if err := v.root.Rename(temporary, name); err != nil {
		return fmt.Errorf("vaultfs: replace %s: %w", id, err)
	}
	return nil
}
