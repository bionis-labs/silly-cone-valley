ALTER TABLE goals ADD COLUMN state_since TEXT NOT NULL DEFAULT '';
ALTER TABLE goals ADD COLUMN since_state TEXT NOT NULL DEFAULT '';
UPDATE goals SET since_state = state;
