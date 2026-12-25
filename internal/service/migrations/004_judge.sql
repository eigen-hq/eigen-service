-- What a person said about an answer nobody had read before it left: 1 it was right, -1 it was not.
ALTER TABLE message ADD COLUMN seen INTEGER NOT NULL DEFAULT 0;
ALTER TABLE message ADD COLUMN seen_by TEXT NOT NULL DEFAULT '';
ALTER TABLE message ADD COLUMN seen_at TEXT NOT NULL DEFAULT '';
