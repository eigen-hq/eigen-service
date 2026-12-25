-- What people gave the agent to learn from: a document, or the company's website. Its words stand in the
-- topics; this says how far reading is and what came of it.
CREATE TABLE x_source (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,                 -- the file's name, or the website's address
  file INTEGER NOT NULL DEFAULT 0,
  url TEXT NOT NULL DEFAULT '',
  text TEXT NOT NULL DEFAULT '',      -- what an assistant gave instead of a file
  state TEXT NOT NULL,                -- reading, done
  fresh TEXT NOT NULL DEFAULT '[]',   -- topics it founded or filled, to be confirmed
  asks TEXT NOT NULL DEFAULT '[]',    -- confirmed topics it would change
  by_name TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
ALTER TABLE lesson ADD COLUMN file INTEGER NOT NULL DEFAULT 0; -- the document it was read in
