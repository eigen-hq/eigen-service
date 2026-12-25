-- They asked for a person here: it stays with one until it is over, also after somebody wrote (S-88).
ALTER TABLE request ADD COLUMN person INTEGER NOT NULL DEFAULT 0;
UPDATE request SET person=1 WHERE EXISTS (SELECT 1 FROM json_each(kinds) WHERE value='person');
