-- How the page where customers ask looks: the logo and the color of the company.
ALTER TABLE house ADD COLUMN color TEXT NOT NULL DEFAULT '';   -- empty: as in the logo; none: black and white; else #rrggbb
ALTER TABLE house ADD COLUMN logo INTEGER NOT NULL DEFAULT 0;  -- a file put in here; 0: the website's

-- Logos as the page shows them: site/<address> or file/<id>. Empty data: there is none worth showing.
CREATE TABLE x_brand (
  src TEXT PRIMARY KEY,
  mime TEXT NOT NULL DEFAULT '',
  data BLOB NOT NULL DEFAULT x'',
  color TEXT NOT NULL DEFAULT '',
  pale INTEGER NOT NULL DEFAULT 0,
  at TEXT NOT NULL
);
