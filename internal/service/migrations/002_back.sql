-- An answer that did not arrive: why, and whether it goes out again by itself.
ALTER TABLE message ADD COLUMN back TEXT NOT NULL DEFAULT '';
ALTER TABLE message ADD COLUMN tries INTEGER NOT NULL DEFAULT 0;
