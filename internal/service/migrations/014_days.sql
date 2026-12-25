-- A public holiday somebody has said something about, so nobody is asked again. What is not as usual then stands in
-- a notice. day is its date, or its name where it is one in a few states only: said once, that holds each year.
CREATE TABLE holiday (
  id INTEGER PRIMARY KEY,
  day TEXT NOT NULL UNIQUE,
  by_name TEXT NOT NULL DEFAULT '',
  at TEXT NOT NULL
);
