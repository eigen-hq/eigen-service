-- How the company answers. One row.
CREATE TABLE house (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  about TEXT NOT NULL DEFAULT '',     -- what the company does, in a few sentences
  voice TEXT NOT NULL DEFAULT '',     -- how we write
  website TEXT NOT NULL DEFAULT '',
  page INTEGER NOT NULL DEFAULT 0,    -- the page where customers ask
  hello TEXT NOT NULL DEFAULT ''      -- what it says at the top
);
INSERT INTO house (id) VALUES (1);

-- Where customers write to.
CREATE TABLE box (
  id INTEGER PRIMARY KEY,
  address TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL DEFAULT '',      -- the sender's name customers see
  place TEXT NOT NULL,                -- cell: a shared mailbox of the cell; own: with any provider
  imap TEXT NOT NULL DEFAULT '',
  smtp TEXT NOT NULL DEFAULT '',
  login TEXT NOT NULL DEFAULT '',
  password TEXT NOT NULL DEFAULT '',  -- sealed
  at TEXT NOT NULL
);
CREATE TABLE x_box (
  box INTEGER PRIMARY KEY,
  read_at TEXT NOT NULL DEFAULT '',
  fault TEXT NOT NULL DEFAULT '',     -- as the API says it
  learned TEXT NOT NULL DEFAULT ''    -- how far learning from old mail is
);
CREATE TABLE x_place (
  box INTEGER NOT NULL,
  folder TEXT NOT NULL,
  valid INTEGER NOT NULL,
  next INTEGER NOT NULL,
  PRIMARY KEY (box, folder)
);

CREATE TABLE customer (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  company TEXT NOT NULL DEFAULT '',
  lang TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',      -- what is good to know about them, never told to them
  at TEXT NOT NULL
);
CREATE UNIQUE INDEX customer_email ON customer(email) WHERE email <> '';

-- What customers ask about: what we tell them, how we go about it, whether the agent answers alone.
CREATE TABLE topic (
  id INTEGER PRIMARY KEY,
  title TEXT NOT NULL,
  covers TEXT NOT NULL DEFAULT '',
  tell TEXT NOT NULL DEFAULT '',      -- may reach customers
  how TEXT NOT NULL DEFAULT '',       -- never reaches customers
  released INTEGER NOT NULL DEFAULT 0,
  released_by TEXT NOT NULL DEFAULT '',
  alone INTEGER NOT NULL DEFAULT 0,
  alone_at TEXT NOT NULL DEFAULT '',
  asked_at TEXT NOT NULL DEFAULT '',  -- when it last asked to be trusted and heard no
  origin TEXT NOT NULL DEFAULT '',    -- mail, website, answer or person
  cause TEXT NOT NULL DEFAULT '',     -- what makes people ask, once someone worked it out
  gone INTEGER NOT NULL DEFAULT 0,
  at TEXT NOT NULL,
  changed_at TEXT NOT NULL
);

-- What it learned, and from where, so a person can look and take it back.
CREATE TABLE lesson (
  id INTEGER PRIMARY KEY,
  topic INTEGER NOT NULL,
  request INTEGER NOT NULL DEFAULT 0,
  what TEXT NOT NULL,                 -- in one sentence
  by_name TEXT NOT NULL DEFAULT '',   -- whose words it was
  act INTEGER NOT NULL DEFAULT 0,     -- undo takes it back
  at TEXT NOT NULL
);
CREATE INDEX lesson_topic ON lesson(topic, id);

CREATE TABLE request (
  id INTEGER PRIMARY KEY AUTOINCREMENT, -- the number customers see, never given twice
  customer INTEGER NOT NULL REFERENCES customer(id),
  box INTEGER REFERENCES box(id) ON DELETE SET NULL,
  channel TEXT NOT NULL,              -- mail, page, phone, assistant, us
  subject TEXT NOT NULL DEFAULT '',
  gist TEXT NOT NULL DEFAULT '',      -- what they want, in one sentence
  topic INTEGER REFERENCES topic(id),
  state TEXT NOT NULL,                -- working, you, waiting, done, aside
  why TEXT NOT NULL DEFAULT '',       -- why it is set aside or done
  kinds TEXT NOT NULL DEFAULT '[]',   -- why a person always looks at it
  urgent INTEGER NOT NULL DEFAULT 0,
  urgent_why TEXT NOT NULL DEFAULT '',
  lang TEXT NOT NULL DEFAULT '',
  owner TEXT NOT NULL DEFAULT '',
  due_at TEXT NOT NULL DEFAULT '',    -- the day we promised, or the law set
  due_why TEXT NOT NULL DEFAULT '',
  waits_since TEXT NOT NULL DEFAULT '', -- since when they wait for us
  happy INTEGER NOT NULL DEFAULT 0,   -- 1 it helped, -1 it did not
  read_to INTEGER NOT NULL DEFAULT 0, -- the last message the agent sorted
  token TEXT NOT NULL,                -- their own link to it
  at TEXT NOT NULL,
  last_at TEXT NOT NULL,
  answered_at TEXT NOT NULL DEFAULT '', -- when the first answer left
  done_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX request_state ON request(state, last_at);
CREATE INDEX request_customer ON request(customer, last_at);
CREATE INDEX request_topic ON request(topic, at);
CREATE UNIQUE INDEX request_token ON request(token);

CREATE TABLE message (
  id INTEGER PRIMARY KEY,
  request INTEGER NOT NULL REFERENCES request(id),
  dir TEXT NOT NULL,                  -- in, out, note
  author TEXT NOT NULL,               -- customer, person, agent
  by_sub TEXT NOT NULL DEFAULT '',
  by_name TEXT NOT NULL DEFAULT '',
  via TEXT NOT NULL DEFAULT '',       -- mail, page, phone
  text TEXT NOT NULL,
  signature TEXT NOT NULL DEFAULT '',
  quote TEXT NOT NULL DEFAULT '',
  subject TEXT NOT NULL DEFAULT '',
  files TEXT NOT NULL DEFAULT '[]',
  mail_id TEXT NOT NULL DEFAULT '',
  refs TEXT NOT NULL DEFAULT '[]',
  draft TEXT NOT NULL DEFAULT '',     -- what the agent had written, where a person sent it
  topics TEXT NOT NULL DEFAULT '[]',
  topic INTEGER NOT NULL DEFAULT 0,   -- the request's topic when it left
  state TEXT NOT NULL DEFAULT '',     -- of an answer: leaving, sent, failed
  send_at TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
CREATE INDEX message_request ON message(request, id);
CREATE UNIQUE INDEX message_mail ON message(mail_id) WHERE mail_id <> '';
CREATE INDEX message_topic ON message(topic, dir, id);

-- Finding by any part of a word.
CREATE VIRTUAL TABLE x_find USING fts5(kind UNINDEXED, id UNINDEXED, text, tokenize='trigram');

-- The first request is 1001: a number that small says how small we are.
INSERT INTO sqlite_sequence (name, seq) VALUES ('request', 1000);
