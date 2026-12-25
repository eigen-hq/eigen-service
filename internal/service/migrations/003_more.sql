-- What someone wrote in another language, in the company's own, for the people who read it here.
ALTER TABLE message ADD COLUMN ours TEXT NOT NULL DEFAULT '';
-- Who else was on the mail.
ALTER TABLE message ADD COLUMN cc TEXT NOT NULL DEFAULT '[]';

-- Customers find the topic's answer on the page before they ask. What it tells everyone who asks
-- by itself, it may show there too.
ALTER TABLE topic ADD COLUMN shown INTEGER NOT NULL DEFAULT 0;
UPDATE topic SET shown=1 WHERE alone=1;

-- What holds for a while and ends by itself: closed until Monday, a delay, a recall.
CREATE TABLE notice (
  id INTEGER PRIMARY KEY,
  text TEXT NOT NULL,
  starts TEXT NOT NULL,               -- the first day
  ends TEXT NOT NULL DEFAULT '',      -- the last day; empty: until someone ends it
  by_name TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);

ALTER TABLE house ADD COLUMN soon INTEGER NOT NULL DEFAULT 0; -- hours until whoever waits hears that someone is on it
ALTER TABLE house ADD COLUMN keep INTEGER NOT NULL DEFAULT 36; -- months a settled request stays: as long as someone may claim something from it (BGB, section 195)
ALTER TABLE house ADD COLUMN imprint TEXT NOT NULL DEFAULT ''; -- where the website says who runs it
ALTER TABLE house ADD COLUMN privacy TEXT NOT NULL DEFAULT ''; -- and what it does with people's data
ALTER TABLE request ADD COLUMN no_by TEXT NOT NULL DEFAULT ''; -- who said it is no request
ALTER TABLE request ADD COLUMN heard_at TEXT NOT NULL DEFAULT ''; -- when they heard it

-- The mail being read right now, and how often that was begun: one that stops the reading is stepped over.
ALTER TABLE x_place ADD COLUMN uid INTEGER NOT NULL DEFAULT 0;
ALTER TABLE x_place ADD COLUMN tries INTEGER NOT NULL DEFAULT 0;
-- Attachments that came and are not here: too many, or too big.
ALTER TABLE message ADD COLUMN lost TEXT NOT NULL DEFAULT '[]';

-- Files someone put on the public page, for a day: until their question comes, and to count how much came.
CREATE TABLE x_upload (
  key TEXT PRIMARY KEY,
  file INTEGER NOT NULL,
  used INTEGER NOT NULL DEFAULT 0,    -- its question came
  at TEXT NOT NULL
);
-- How often an answer on the page was enough.
CREATE TABLE x_served (
  topic INTEGER NOT NULL,
  day TEXT NOT NULL,
  n INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (topic, day)
);
