package vaultfs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const readmeText = `# Silly-Cone Valley records

This folder is the records vault of Silly-Cone Valley. You can open it in Obsidian or any editor.

- ` + "`personas/<id>/notes/`" + ` holds the notes a persona saved.
- ` + "`decisions/`" + ` holds one record for each plan you approved.
- ` + "`standups/`" + ` holds the standups.
- ` + "`research/`" + ` holds the research the researcher did from the web. Each record says it is untrusted, so check a source before you rely on a claim.

It is a git repository and the engine commits to it. Each record the engine writes is its own commit, with the author set to whoever wrote it and the trailers Silly-Cone-Valley-Persona, Silly-Cone-Valley-Item and Silly-Cone-Valley-Run. Anything you change is committed for you with the author ` + "`owner`" + `.

The engine never adds a remote and never pushes. A note you delete stays in the git history. To erase it for good you have to rewrite that history by hand.
`

const gitignoreText = ".obsidian/\n.trash/\n.DS_Store\n.tmp-*\n"

func (r *repo) start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.root.Lstat(".git"); errors.Is(err, fs.ErrNotExist) {
		if err := r.initialise(ctx); err != nil {
			return err
		}
	}
	r.clearStaleLocks()
	if r.check() != nil {
		return nil
	}
	r.setProblem(r.settle(ctx))
	return nil
}

func (r *repo) settle(ctx context.Context) error {
	unborn, err := r.unborn(ctx)
	if err != nil {
		return err
	}
	if unborn {
		return r.firstCommit(ctx)
	}
	return r.commitEverything(ctx)
}

func (r *repo) initialise(ctx context.Context) error {
	_, err := r.run(ctx, call{args: []string{"init", "--quiet", "--initial-branch=main", "--template=" + r.hooks}})
	if err != nil {
		return fmt.Errorf("vaultfs: make the vault a git repository: %w", err)
	}
	return nil
}

func (r *repo) unborn(ctx context.Context) (bool, error) {
	_, err := r.run(ctx, call{args: []string{"rev-parse", "--verify", "--quiet", "--end-of-options", "HEAD"}})
	if failed, ok := errors.AsType[*gitError](err); ok && failed.exitCode() == 1 {
		return true, nil
	}
	return false, err
}

func (r *repo) firstCommit(ctx context.Context) error {
	for name, text := range map[string]string{"README.md": readmeText, ".gitignore": gitignoreText} {
		if err := r.createIfMissing(name, text); err != nil {
			return err
		}
	}
	message, err := messageOf("engine: start the vault", "engine", domain.RecordUnset, domain.RecordUnset)
	if err != nil {
		return err
	}
	return r.retryingOnLock(ctx, func() error {
		if _, err := r.run(ctx, call{args: []string{"add", "--all"}}); err != nil {
			return err
		}
		_, err := r.run(ctx, call{args: []string{"commit", "--quiet", "-m", message}})
		return err
	})
}

func (r *repo) createIfMissing(name, text string) error {
	file, err := r.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("vaultfs: write %s: %w", name, err)
	}
	_, writeErr := file.WriteString(text)
	return errors.Join(writeErr, file.Close())
}
