-- When a run started and when it ended, RFC 3339; '' for a run made before the times were kept, and while it is still going.
ALTER TABLE runs ADD COLUMN started_at TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN ended_at TEXT NOT NULL DEFAULT '';
