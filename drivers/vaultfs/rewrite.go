package vaultfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

var errNameTaken = &domain.ConflictError{Reason: "a record is already kept under that name"}

func (v *Vault) Rewrite(ctx context.Context, from domain.RecordID, baseHash string, next domain.Record) (string, error) {
	name, err := v.lockForChange(ctx, from)
	if err != nil {
		return "", err
	}
	defer v.edits.Unlock()
	_, info, err := v.unchanged(from, name, baseHash)
	if err != nil {
		return "", err
	}
	data := encode(next)
	if next.ID() == from {
		v.git.claims.take(from.Path())
		if err := v.swap(from, name, data, info.Mode().Perm(), baseHash); err != nil {
			v.git.claims.drop(from.Path())
			return "", err
		}
		return contentHash(data), nil
	}
	if err := v.root.MkdirAll(filepath.FromSlash(path.Dir(next.ID().Path())), 0o700); err != nil {
		return "", fmt.Errorf("vaultfs: make the folder of %s: %w", next.ID(), err)
	}
	v.git.claims.take(next.ID().Path())
	v.git.claims.take(from.Path())
	release := func() {
		v.git.claims.drop(next.ID().Path())
		v.git.claims.drop(from.Path())
	}
	switch err := v.linkNew(next); {
	case errors.Is(err, fs.ErrExist):
		release()
		return "", errNameTaken
	case err != nil:
		release()
		return "", fmt.Errorf("vaultfs: write %s: %w", next.ID(), err)
	}
	if _, _, err := v.unchanged(from, name, baseHash); err != nil {
		release()
		return "", errors.Join(err, v.root.Remove(filepath.FromSlash(next.ID().Path())))
	}
	if err := v.root.Remove(name); err != nil {
		release()
		return "", fmt.Errorf("vaultfs: remove %s after its move: %w", from, err)
	}
	return contentHash(data), nil
}

func (v *Vault) Remove(ctx context.Context, id domain.RecordID, baseHash string) error {
	name, err := v.lockForChange(ctx, id)
	if err != nil {
		return err
	}
	defer v.edits.Unlock()
	if _, _, err := v.unchanged(id, name, baseHash); err != nil {
		return err
	}
	v.git.claims.take(id.Path())
	if err := v.root.Remove(name); err != nil {
		v.git.claims.drop(id.Path())
		return fmt.Errorf("vaultfs: remove %s: %w", id, err)
	}
	return nil
}

func (v *Vault) lockForChange(ctx context.Context, id domain.RecordID) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if _, err := domain.ParseRecordID(id.String()); err != nil {
		return "", err
	}
	if first, _, _ := strings.Cut(id.Path(), "/"); v.blocked[first].problem != "" {
		return "", &records.ReadOnlyError{Reason: v.blocked[first].problem}
	}
	v.edits.Lock()
	if err := v.commitDirty(ctx, id.Path()); err != nil {
		v.edits.Unlock()
		return "", fmt.Errorf("%w: the record has a change that git could not take yet: %w", records.ErrBusy, err)
	}
	return filepath.FromSlash(id.Path()), nil
}

func (v *Vault) Recover(ctx context.Context, id domain.RecordID) (records.Found, error) {
	if _, err := domain.ParseRecordID(id.String()); err != nil {
		return records.Found{}, err
	}
	r := v.git
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.inspect(); err != nil {
		return records.Found{}, err
	}
	out, err := r.run(ctx, call{args: []string{"rev-list", "-n", "1", "HEAD", "--", id.Path()}})
	if err != nil {
		return records.Found{}, err
	}
	last := strings.TrimSpace(string(out))
	if last == "" {
		return records.Found{}, fmt.Errorf("%w: the vault's history never held %s", fs.ErrNotExist, id)
	}
	data, err := r.run(ctx, call{args: []string{"show", last + "^:" + id.Path()}})
	if err != nil {
		if data, err = r.run(ctx, call{args: []string{"show", last + ":" + id.Path()}}); err != nil {
			return records.Found{}, fmt.Errorf("%w: %s could not be read from the vault's history: %w", fs.ErrNotExist, id, err)
		}
	}
	found := records.Found{ID: id, Path: id.Path(), Hash: contentHash(data)}
	if found.Record, found.Legacy, err = decode(id, data); err != nil {
		found.Problem, found.Raw = err.Error(), string(data)
	}
	return found, nil
}
