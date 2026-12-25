-- What came from the public page, for a day, by the key the page gave it: when the way back was cut and
-- it is sent once more, it is still one question.
CREATE TABLE x_asked (
  key TEXT PRIMARY KEY,
  request INTEGER NOT NULL,
  at TEXT NOT NULL
);
