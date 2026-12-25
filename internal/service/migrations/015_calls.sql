-- Since when it lies with the colleague who has it: longer than a working day, and everyone sees it.
ALTER TABLE request ADD COLUMN owner_at TEXT NOT NULL DEFAULT '';
-- Who said how urgent it is, by their sub; empty: whoever read it. What a person said no reading takes back.
ALTER TABLE request ADD COLUMN urgent_by TEXT NOT NULL DEFAULT '';
