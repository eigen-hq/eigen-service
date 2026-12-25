-- What people did so that customers need not ask any more, and how many asked in the week before.
ALTER TABLE topic ADD COLUMN ended TEXT NOT NULL DEFAULT '';
ALTER TABLE topic ADD COLUMN ended_at TEXT NOT NULL DEFAULT '';
ALTER TABLE topic ADD COLUMN ended_n INTEGER NOT NULL DEFAULT 0;
