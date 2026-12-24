-- What the failed checks of the goal's pull request logged, framed as data for the host and the builders; '' for every other goal.
ALTER TABLE goals ADD COLUMN check_logs TEXT NOT NULL DEFAULT '';
