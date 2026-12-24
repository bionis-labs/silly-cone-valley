CREATE TABLE schedules (
    id TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    made_by TEXT NOT NULL,
    enabled INTEGER NOT NULL,
    definition TEXT NOT NULL,
    progress TEXT NOT NULL
);

ALTER TABLE goals ADD COLUMN schedule_id TEXT NOT NULL DEFAULT '';
