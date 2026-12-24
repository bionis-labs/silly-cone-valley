CREATE TABLE schedule_notes (
  schedule_id TEXT PRIMARY KEY,
  persona_id TEXT NOT NULL,
  run_id TEXT NOT NULL,
  seq INTEGER NOT NULL,
  change TEXT NOT NULL,
  name TEXT NOT NULL,
  was TEXT NOT NULL,
  at TEXT NOT NULL
);
CREATE INDEX schedule_notes_by_persona ON schedule_notes(persona_id, seq);
