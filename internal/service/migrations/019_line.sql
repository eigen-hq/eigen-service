-- The number they called from, where it is another than the one we have for them: they are called back there.
ALTER TABLE request ADD COLUMN phone TEXT NOT NULL DEFAULT '';
