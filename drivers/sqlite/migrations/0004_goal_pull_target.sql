-- The pull request a goal works on: its address, the pull request's own branch and the root it belongs to; '' for a goal that opens a pull request of its own.
ALTER TABLE goals ADD COLUMN pull_address TEXT NOT NULL DEFAULT '';
ALTER TABLE goals ADD COLUMN pull_branch TEXT NOT NULL DEFAULT '';
ALTER TABLE goals ADD COLUMN pull_root TEXT NOT NULL DEFAULT '';
