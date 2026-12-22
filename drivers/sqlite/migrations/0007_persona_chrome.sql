ALTER TABLE personas ADD COLUMN chrome TEXT NOT NULL DEFAULT '' CHECK (chrome IN ('', 'on', 'off'));
