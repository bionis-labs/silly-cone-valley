-- The amendment of a running goal that waits to be decided, as JSON: the reason, a new brief, the tasks to add and the tasks to drop; '' when none waits.
ALTER TABLE goals ADD COLUMN amendment TEXT NOT NULL DEFAULT '';
