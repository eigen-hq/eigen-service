-- The number the page where customers ask gives to whoever would rather call.
ALTER TABLE house ADD COLUMN phone TEXT NOT NULL DEFAULT '';
-- What customers read there, in the page's other language, by the hash of what it was made from. Without a
-- text it could not be said without losing or adding something: the original shows.
CREATE TABLE x_tongue (
  hash TEXT NOT NULL,
  lang TEXT NOT NULL,
  title TEXT NOT NULL,
  text TEXT NOT NULL,
  at TEXT NOT NULL,
  PRIMARY KEY (hash, lang)
);
-- When people here answered: by when the next answer mostly comes is worked out from that.
CREATE INDEX message_byhand ON message(at) WHERE dir='out' AND author='person';
-- It writes because of what makes many write right now: one answer to all of them settles it.
ALTER TABLE request ADD COLUMN wave INTEGER NOT NULL DEFAULT 0;
