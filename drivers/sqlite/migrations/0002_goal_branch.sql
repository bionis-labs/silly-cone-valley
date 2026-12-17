-- The branch a goal's work lands on; '' for a goal made before branches were named after the goal, which keeps the branch derived from its id.
ALTER TABLE goals ADD COLUMN branch TEXT NOT NULL DEFAULT '';
